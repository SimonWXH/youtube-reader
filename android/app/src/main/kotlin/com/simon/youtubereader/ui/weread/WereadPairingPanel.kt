package com.simon.youtubereader.ui.weread

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WEREAD_PAIR_SERVICE_TYPE
import com.simon.youtubereader.data.WereadPairErrorKind
import com.simon.youtubereader.data.WereadPairPayload
import com.simon.youtubereader.data.WereadPairPrecheckResult
import com.simon.youtubereader.data.WereadPairClaimResult
import com.simon.youtubereader.data.WereadPairingClient
import com.simon.youtubereader.data.WereadRepository
import com.simon.youtubereader.data.WereadSyncResult
import com.simon.youtubereader.data.parseWereadPairPayload
import com.simon.youtubereader.ui.LocalAppDarkTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.net.Inet4Address
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

private const val PAIR_MODE_SCAN = "scan"
private const val PAIR_MODE_MANUAL = "manual"

private sealed interface PairStage {
    data object Idle : PairStage
    data class Pairing(val addr: String) : PairStage
    data object Success : PairStage
    data class Expired(val revoked: Boolean) : PairStage
    data object NetworkError : PairStage
    data object MacSignedOut : PairStage
    data object SyncFailed : PairStage
}

private sealed interface PairOutcome {
    data class Success(val result: WereadSyncResult.Success) : PairOutcome
    data class Error(val error: WereadPairErrorKind, val attemptsLeft: Int) : PairOutcome
    data object SyncFailure : PairOutcome
}

private sealed interface ManualIssue {
    data class WrongCode(val attemptsLeft: Int) : ManualIssue
    data object InvalidInput : ManualIssue
    data object InvalidQr : ManualIssue
}

private data class DiscoveredMac(val name: String, val addr: String)

/**
 * "Pair from Mac" flow: scan the Mac's one-time QR code with CameraX + ZXing
 * Core, or enter the address and 6-digit code by hand (prefilled from NSD when
 * available). The received cookie is verified with `syncWithCookie` first, so
 * a failed check leaves any previous sign-in untouched.
 */
@Composable
fun WereadPairingPanel(
    repository: WereadRepository,
    onBusyChange: (Boolean) -> Unit,
    onSynced: (WereadSyncResult.Success) -> Unit,
    onDone: () -> Unit,
    onSwitchToManual: () -> Unit,
    onCancel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val client = remember { WereadPairingClient() }

    var mode by rememberSaveable { mutableStateOf(PAIR_MODE_SCAN) }
    var stage by remember { mutableStateOf<PairStage>(PairStage.Idle) }
    var manualAddr by rememberSaveable { mutableStateOf("") }
    var manualCode by rememberSaveable { mutableStateOf("") }
    var manualIssue by remember { mutableStateOf<ManualIssue?>(null) }
    var discovered by remember { mutableStateOf<DiscoveredMac?>(null) }

    var cameraGranted by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) ==
                PackageManager.PERMISSION_GRANTED,
        )
    }
    // Android 17 (API 37) blocks LAN sockets and NSD until ACCESS_LOCAL_NETWORK
    // is granted; older releases grant local access with INTERNET.
    var localNetGranted by remember { mutableStateOf(hasLocalNetworkAccess(context)) }
    var localNetDenied by remember { mutableStateOf(false) }
    var pendingAction by remember { mutableStateOf<(() -> Unit)?>(null) }
    val localNetLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        localNetGranted = granted
        localNetDenied = !granted
        val action = pendingAction
        pendingAction = null
        if (granted && action != null) action()
    }
    var permissionAsked by rememberSaveable { mutableStateOf(false) }
    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        cameraGranted = granted
        permissionAsked = true
        if (!granted) mode = PAIR_MODE_MANUAL
    }
    LaunchedEffect(Unit) {
        if (!cameraGranted && !permissionAsked) {
            permissionLauncher.launch(Manifest.permission.CAMERA)
        }
    }

    fun requireLocalNetwork(action: () -> Unit) {
        if (localNetGranted) {
            action()
            return
        }
        if (Build.VERSION.SDK_INT >= 37) {
            pendingAction = action
            localNetLauncher.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
        } else {
            localNetGranted = true
            action()
        }
    }

    fun startPair(payload: WereadPairPayload) {
        if (stage is PairStage.Pairing) return
        manualIssue = null
        stage = PairStage.Pairing(payload.addr)
        onBusyChange(true)
        scope.launch {
            val outcome = withContext(Dispatchers.IO) {
                when (val pre = client.precheck(payload.addr)) {
                    is WereadPairPrecheckResult.Failure -> if (pre.error == WereadPairErrorKind.NETWORK) {
                        // Older Mac builds may not answer /pair/info; still try the claim.
                        claimAndSync(client, repository, payload)
                    } else {
                        PairOutcome.Error(pre.error, 0)
                    }
                    is WereadPairPrecheckResult.Ready -> claimAndSync(client, repository, payload)
                }
            }
            onBusyChange(false)
            applyOutcome(outcome, { stage = it }, { manualIssue = it })
            if (outcome is PairOutcome.Success) onSynced(outcome.result)
        }
    }

    fun pairWithPermission(payload: WereadPairPayload) {
        if (stage is PairStage.Pairing) return
        requireLocalNetwork { startPair(payload) }
    }

    fun performManual(addr: String, code: String) {
        if (stage is PairStage.Pairing) return
        // Reuse the manual path: empty token identifies the single session.
        manualIssue = null
        stage = PairStage.Pairing(addr)
        onBusyChange(true)
        scope.launch {
            val outcome = withContext(Dispatchers.IO) {
                when (val pre = client.precheck(addr)) {
                    is WereadPairPrecheckResult.Failure -> if (pre.error == WereadPairErrorKind.NETWORK) {
                        manualClaimAndSync(client, repository, addr, code)
                    } else {
                        PairOutcome.Error(pre.error, 0)
                    }
                    is WereadPairPrecheckResult.Ready -> manualClaimAndSync(client, repository, addr, code)
                }
            }
            onBusyChange(false)
            applyOutcome(outcome, { stage = it }, { manualIssue = it })
            if (outcome is PairOutcome.Success) onSynced(outcome.result)
        }
    }

    val nsdAllowed = localNetGranted && stage is PairStage.Idle
    fun startManual() {
        if (stage is PairStage.Pairing) return
        val addr = manualAddr.trim()
        val code = manualCode.trim()
        if (addr.isEmpty() || code.length != 6) {
            manualIssue = ManualIssue.InvalidInput
            stage = PairStage.Idle
            return
        }
        if (stage is PairStage.Idle && mode == PAIR_MODE_MANUAL) {
            requireLocalNetwork { performManual(addr, code) }
        }
    }

    DisposableEffect(context, nsdAllowed) {
        val nsd = context.getSystemService(Context.NSD_SERVICE) as? NsdManager
        var listener: NsdManager.DiscoveryListener? = null
        if (nsd != null && nsdAllowed) {
            val resolveListener = object : NsdManager.ResolveListener {
                override fun onResolveFailed(serviceInfo: NsdServiceInfo?, errorCode: Int) = Unit

                override fun onServiceResolved(serviceInfo: NsdServiceInfo?) {
                    if (serviceInfo == null) return
                    val host = bestIPv4Host(serviceInfo) ?: return
                    discovered = DiscoveredMac(serviceInfo.serviceName ?: "Mac", "$host:${serviceInfo.port}")
                }
            }
            val discovery = object : NsdManager.DiscoveryListener {
                override fun onDiscoveryStarted(regType: String?) = Unit
                @Suppress("DEPRECATION")
                override fun onServiceFound(serviceInfo: NsdServiceInfo?) {
                    try {
                        nsd.resolveService(serviceInfo, resolveListener)
                    } catch (_: Exception) {
                    }
                }

                override fun onServiceLost(serviceInfo: NsdServiceInfo?) {
                    if (discovered?.name == serviceInfo?.serviceName) discovered = null
                }

                override fun onDiscoveryStopped(serviceType: String?) = Unit
                override fun onStartDiscoveryFailed(serviceType: String?, errorCode: Int) {
                    try {
                        nsd.stopServiceDiscovery(this)
                    } catch (_: Exception) {
                    }
                }

                override fun onStopDiscoveryFailed(serviceType: String?, errorCode: Int) = Unit
            }
            listener = discovery
            try {
                nsd.discoverServices(WEREAD_PAIR_SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, discovery)
            } catch (_: Exception) {
                listener = null
            }
        }
        onDispose {
            val active = listener
            val manager = nsd
            if (active != null && manager != null) {
                try {
                    manager.stopServiceDiscovery(active)
                } catch (_: Exception) {
                }
            }
        }
    }

    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (stage is PairStage.Idle && localNetDenied) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.errorContainer,
                contentColor = MaterialTheme.colorScheme.onErrorContainer,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(start = 11.dp, end = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.weread_pair_local_network_denied),
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = {
                            pendingAction = null
                            localNetLauncher.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
                        },
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(stringResource(R.string.weread_pair_local_network_action))
                    }
                }
            }
        }
        when (val current = stage) {
            is PairStage.Pairing -> {
                PairBanner(text = stringResource(R.string.weread_pair_connecting, current.addr), busy = true)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    OutlinedButton(onClick = onCancel, modifier = Modifier.height(48.dp)) {
                        Text(stringResource(R.string.weread_pair_cancel))
                    }
                }
            }

            is PairStage.Success -> {
                val okDark = LocalAppDarkTheme.current
                val okContainer = if (okDark) Color(0xFF203C2E) else Color(0xFFD8F0E2)
                val okInk = if (okDark) Color(0xFF8DC7A9) else Color(0xFF2E6B4E)
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = okContainer,
                    contentColor = okInk,
                ) {
                    Column(Modifier.padding(horizontal = 11.dp, vertical = 9.dp)) {
                        Text(
                            text = "✓ " + stringResource(R.string.weread_pair_success_title),
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = stringResource(R.string.weread_pair_success_body),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    Button(onClick = onDone, modifier = Modifier.height(48.dp)) {
                        Text(stringResource(R.string.weread_pair_open_shelf))
                    }
                }
            }

            is PairStage.Expired -> {
                PairErrorBanner(
                    text = stringResource(
                        if (current.revoked) R.string.weread_pair_revoked else R.string.weread_pair_expired,
                    ),
                )
                RetryRow(
                    onRetry = { manualIssue = null; stage = PairStage.Idle },
                    onSwitchToManual = onSwitchToManual,
                )
            }

            is PairStage.NetworkError -> {
                PairErrorBanner(text = stringResource(R.string.weread_pair_network_error))
                RetryRow(
                    onRetry = { manualIssue = null; stage = PairStage.Idle },
                    onSwitchToManual = onSwitchToManual,
                )
            }

            is PairStage.MacSignedOut -> {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerHigh,
                    contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                ) {
                    Text(
                        text = stringResource(R.string.weread_pair_mac_signed_out),
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(horizontal = 11.dp, vertical = 9.dp),
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    Button(onClick = onSwitchToManual, modifier = Modifier.height(48.dp)) {
                        Text(stringResource(R.string.weread_pair_switch_manual))
                    }
                }
            }

            is PairStage.SyncFailed -> {
                PairErrorBanner(text = stringResource(R.string.weread_pair_sync_failed))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    Button(onClick = onSwitchToManual, modifier = Modifier.height(48.dp)) {
                        Text(stringResource(R.string.weread_pair_switch_manual))
                    }
                }
            }

            is PairStage.Idle -> {
                if (mode == PAIR_MODE_SCAN) {
                    ScanModeBody(
                        cameraGranted = cameraGranted,
                        discovered = discovered,
                        issue = manualIssue,
                        onPermissionAsk = { permissionLauncher.launch(Manifest.permission.CAMERA) },
                        onDecoded = { text ->
                            val payload = parseWereadPairPayload(text)
                            if (payload == null) {
                                manualIssue = ManualIssue.InvalidQr
                            } else {
                                pairWithPermission(payload)
                            }
                        },
                        onUseDiscovered = { device ->
                            manualAddr = device.addr
                            manualIssue = null
                            mode = PAIR_MODE_MANUAL
                        },
                        onSwitchToManual = {
                            manualIssue = null
                            mode = PAIR_MODE_MANUAL
                        },
                        onCancel = onCancel,
                    )
                } else {
                    ManualModeBody(
                        addr = manualAddr,
                        code = manualCode,
                        issue = manualIssue,
                        discovered = discovered,
                        onAddrChange = {
                            manualAddr = it.trim()
                            if (manualIssue is ManualIssue.InvalidInput) manualIssue = null
                        },
                        onCodeChange = { raw ->
                            manualCode = raw.filter { it in '0'..'9' }.take(6)
                            if (manualIssue != null) manualIssue = null
                        },
                        onUseDiscovered = { device ->
                            manualAddr = device.addr
                            if (manualIssue is ManualIssue.InvalidInput) manualIssue = null
                        },
                        onSubmit = { startManual() },
                        onSwitchToScan = {
                            manualIssue = null
                            mode = PAIR_MODE_SCAN
                        },
                        onCancel = onCancel,
                    )
                }
            }
        }
    }
}

private fun applyOutcome(
    outcome: PairOutcome,
    setStage: (PairStage) -> Unit,
    setIssue: (ManualIssue?) -> Unit,
) {
    when (outcome) {
        is PairOutcome.Success -> setStage(PairStage.Success)
        PairOutcome.SyncFailure -> setStage(PairStage.SyncFailed)
        is PairOutcome.Error -> when (outcome.error) {
            WereadPairErrorKind.EXPIRED -> setStage(PairStage.Expired(false))
            WereadPairErrorKind.REVOKED -> setStage(PairStage.Expired(true))
            WereadPairErrorKind.NOT_LOGGED_IN -> setStage(PairStage.MacSignedOut)
            WereadPairErrorKind.WRONG_CODE -> {
                setIssue(ManualIssue.WrongCode(outcome.attemptsLeft))
                setStage(PairStage.Idle)
            }
            WereadPairErrorKind.INVALID_PAYLOAD, WereadPairErrorKind.BAD_REQUEST -> {
                setIssue(ManualIssue.InvalidInput)
                setStage(PairStage.Idle)
            }
            WereadPairErrorKind.NETWORK, WereadPairErrorKind.BAD_RESPONSE -> setStage(PairStage.NetworkError)
        }
    }
}

private fun claimAndSync(
    client: WereadPairingClient,
    repository: WereadRepository,
    payload: WereadPairPayload,
): PairOutcome = when (val claim = client.claim(payload)) {
    is WereadPairClaimResult.Success -> when (val sync = repository.syncWithCookie(claim.cookie)) {
        is WereadSyncResult.Success -> PairOutcome.Success(sync)
        is WereadSyncResult.Failure -> PairOutcome.SyncFailure
    }
    is WereadPairClaimResult.Failure -> PairOutcome.Error(claim.error, claim.attemptsLeft)
}

private fun manualClaimAndSync(
    client: WereadPairingClient,
    repository: WereadRepository,
    addr: String,
    code: String,
): PairOutcome = when (val claim = client.claimManual(addr, code)) {
    is WereadPairClaimResult.Success -> when (val sync = repository.syncWithCookie(claim.cookie)) {
        is WereadSyncResult.Success -> PairOutcome.Success(sync)
        is WereadSyncResult.Failure -> PairOutcome.SyncFailure
    }
    is WereadPairClaimResult.Failure -> PairOutcome.Error(claim.error, claim.attemptsLeft)
}

private fun hasLocalNetworkAccess(context: Context): Boolean {
    if (Build.VERSION.SDK_INT < 37) return true
    return ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_LOCAL_NETWORK) ==
        PackageManager.PERMISSION_GRANTED
}

private fun bestIPv4Host(info: NsdServiceInfo): String? {
    val hosts: List<java.net.InetAddress> = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
        info.hostAddresses
    } else {
        @Suppress("DEPRECATION")
        listOfNotNull(info.host)
    }
    val picked = hosts.firstOrNull { it is Inet4Address } ?: hosts.firstOrNull() ?: return null
    return picked.hostAddress
}

@Composable
private fun PairBanner(text: String, busy: Boolean) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 11.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (busy) {
                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
            }
            Text(text = text, style = MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
private fun PairErrorBanner(text: String) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.padding(horizontal = 11.dp, vertical = 9.dp),
        )
    }
}

@Composable
private fun RetryRow(onRetry: () -> Unit, onSwitchToManual: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        OutlinedButton(onClick = onSwitchToManual, modifier = Modifier.height(48.dp)) {
            Text(stringResource(R.string.weread_pair_switch_manual))
        }
        Button(onClick = onRetry, modifier = Modifier.height(48.dp)) {
            Text(stringResource(R.string.weread_pair_retry))
        }
    }
}

@Composable
private fun DiscoveredRow(device: DiscoveredMac?, useLabel: String, onUse: (DiscoveredMac) -> Unit) {
    if (device == null) return
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 10.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = stringResource(R.string.weread_pair_found, device.addr),
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.weight(1f),
            )
            TextButton(onClick = { onUse(device) }, modifier = Modifier.height(48.dp)) {
                Text(useLabel, fontWeight = FontWeight.SemiBold)
            }
        }
    }
}

@Composable
private fun ScanModeBody(
    cameraGranted: Boolean,
    discovered: DiscoveredMac?,
    issue: ManualIssue?,
    onPermissionAsk: () -> Unit,
    onDecoded: (String) -> Unit,
    onUseDiscovered: (DiscoveredMac) -> Unit,
    onSwitchToManual: () -> Unit,
    onCancel: () -> Unit,
) {
    if (cameraGranted) {
        QrViewfinder(onDecoded = onDecoded)
    } else {
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = stringResource(R.string.weread_pair_permission),
                    style = MaterialTheme.typography.bodySmall,
                )
                OutlinedButton(onClick = onPermissionAsk, modifier = Modifier.height(48.dp)) {
                    Text(stringResource(R.string.weread_pair_grant_camera))
                }
            }
        }
    }
    DiscoveredRow(
        device = discovered,
        useLabel = stringResource(R.string.weread_pair_use),
        onUse = onUseDiscovered,
    )
    if (issue is ManualIssue.InvalidQr) {
        Text(
            text = stringResource(R.string.weread_pair_invalid_qr),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
    }
    Text(
        text = stringResource(R.string.weread_pair_hint),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        OutlinedButton(onClick = onCancel, modifier = Modifier.height(48.dp)) {
            Text(stringResource(R.string.weread_pair_cancel))
        }
        OutlinedButton(onClick = onSwitchToManual, modifier = Modifier.height(48.dp)) {
            Text(stringResource(R.string.weread_pair_manual_mode))
        }
    }
}

@Composable
private fun ManualModeBody(
    addr: String,
    code: String,
    issue: ManualIssue?,
    discovered: DiscoveredMac?,
    onAddrChange: (String) -> Unit,
    onCodeChange: (String) -> Unit,
    onUseDiscovered: (DiscoveredMac) -> Unit,
    onSubmit: () -> Unit,
    onSwitchToScan: () -> Unit,
    onCancel: () -> Unit,
) {
    DiscoveredRow(
        device = discovered,
        useLabel = stringResource(R.string.weread_pair_use),
        onUse = onUseDiscovered,
    )
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
        TextButton(onClick = onSwitchToScan, modifier = Modifier.height(40.dp)) {
            Text(stringResource(R.string.weread_pair_scan_mode))
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = stringResource(R.string.weread_pair_manual_addr),
            style = MaterialTheme.typography.labelMedium,
            fontWeight = FontWeight.SemiBold,
        )
        OutlinedTextField(
            value = addr,
            onValueChange = onAddrChange,
            placeholder = { Text(stringResource(R.string.weread_pair_manual_addr_hint), fontFamily = FontFamily.Monospace) },
            singleLine = true,
            textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 14.sp),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
            isError = issue is ManualIssue.InvalidInput,
            modifier = Modifier.fillMaxWidth(),
        )
    }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = stringResource(R.string.weread_pair_manual_code),
            style = MaterialTheme.typography.labelMedium,
            fontWeight = FontWeight.SemiBold,
        )
        OutlinedTextField(
            value = code,
            onValueChange = onCodeChange,
            placeholder = { Text(stringResource(R.string.weread_pair_manual_code_hint), fontFamily = FontFamily.Monospace) },
            singleLine = true,
            textStyle = TextStyle(
                fontFamily = FontFamily.Monospace,
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = 2.sp,
            ),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            isError = issue is ManualIssue.WrongCode || issue is ManualIssue.InvalidInput,
            supportingText = when (issue) {
                is ManualIssue.WrongCode -> {
                    { Text(stringResource(R.string.weread_pair_wrong_code, issue.attemptsLeft)) }
                }
                is ManualIssue.InvalidInput -> {
                    { Text(stringResource(R.string.weread_pair_invalid_input)) }
                }
                else -> null
            },
            modifier = Modifier.fillMaxWidth(),
        )
    }
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        OutlinedButton(onClick = onCancel, modifier = Modifier.height(48.dp)) {
            Text(stringResource(R.string.weread_pair_cancel))
        }
        Button(
            onClick = onSubmit,
            enabled = addr.isNotBlank() && code.length == 6,
            modifier = Modifier.height(48.dp),
        ) {
            Text(stringResource(R.string.weread_pair_receive), maxLines = 1)
        }
    }
}

@Composable
private fun QrViewfinder(onDecoded: (String) -> Unit) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val previewView = remember {
        PreviewView(context).apply {
            scaleType = PreviewView.ScaleType.FILL_CENTER
            // TextureView-backed preview stays inside the view hierarchy, which
            // keeps it visible in screenshots and avoids a surface punch-through.
            implementationMode = PreviewView.ImplementationMode.COMPATIBLE
        }
    }
    val decoded = remember { AtomicBoolean(false) }
    DisposableEffect(lifecycleOwner) {
        val executor = Executors.newSingleThreadExecutor()
        val mainExecutor = ContextCompat.getMainExecutor(context)
        val future = ProcessCameraProvider.getInstance(context)
        future.addListener(
            {
                try {
                    val provider = future.get()
                    val preview = Preview.Builder().build().also {
                        it.setSurfaceProvider(previewView.surfaceProvider)
                    }
                    val analysis = ImageAnalysis.Builder()
                        .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                        .build()
                    val reader = MultiFormatReader().apply {
                        setHints(
                            mapOf(
                                DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                                DecodeHintType.TRY_HARDER to true,
                            ),
                        )
                    }
                    analysis.setAnalyzer(executor) { image ->
                        analyzeQrImage(image, reader, decoded) { text ->
                            mainExecutor.execute { onDecoded(text) }
                        }
                    }
                    provider.unbindAll()
                    provider.bindToLifecycle(
                        lifecycleOwner,
                        CameraSelector.DEFAULT_BACK_CAMERA,
                        preview,
                        analysis,
                    )
                } catch (_: Exception) {
                    // Camera unavailable: manual entry stays on screen.
                }
            },
            mainExecutor,
        )
        onDispose {
            try {
                if (future.isDone) future.get().unbindAll()
            } catch (_: Exception) {
            }
            executor.shutdown()
        }
    }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(180.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(Color(0xFF14161A)),
        contentAlignment = Alignment.Center,
    ) {
        AndroidView(factory = { previewView }, modifier = Modifier.fillMaxSize())
        Box(
            modifier = Modifier
                .size(96.dp)
                .border(2.dp, Color.White.copy(alpha = 0.85f), RoundedCornerShape(12.dp)),
        )
        Text(
            text = stringResource(R.string.weread_pair_scan_hint),
            style = MaterialTheme.typography.labelSmall,
            color = Color.White.copy(alpha = 0.85f),
            textAlign = TextAlign.Center,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(bottom = 10.dp),
        )
    }
}

private fun analyzeQrImage(
    image: ImageProxy,
    reader: MultiFormatReader,
    decoded: AtomicBoolean,
    onDecoded: (String) -> Unit,
) {
    try {
        if (decoded.get()) return
        val plane = image.planes[0]
        val buffer = plane.buffer
        val width = image.width
        val height = image.height
        val rowStride = plane.rowStride
        buffer.rewind()
        val luminance = ByteArray(width * height)
        var rowOffset = 0
        var outOffset = 0
        for (row in 0 until height) {
            buffer.position(rowOffset)
            buffer.get(luminance, outOffset, width)
            outOffset += width
            rowOffset += rowStride
        }
        val source = PlanarYUVLuminanceSource(
            luminance, width, height, 0, 0, width, height, false,
        )
        val bitmap = BinaryBitmap(HybridBinarizer(source))
        val result = try {
            reader.decodeWithState(bitmap)
        } catch (_: Exception) {
            null
        } finally {
            try {
                reader.reset()
            } catch (_: Exception) {
            }
        }
        val text = result?.text
        if (!text.isNullOrBlank() && !decoded.getAndSet(true)) {
            onDecoded(text)
        }
    } catch (_: Exception) {
        // A single unreadable frame must not stop the analyzer loop.
    } finally {
        image.close()
    }
}
