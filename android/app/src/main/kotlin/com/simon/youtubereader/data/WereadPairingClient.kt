package com.simon.youtubereader.data

import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.math.BigInteger
import java.net.HttpURLConnection
import java.net.URL
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.Mac
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

/**
 * One-time LAN pairing with the Mac client: payload parsing, claim request and
 * AES-256-GCM unsealing. Scanned claims key from the one-time token; manual
 * claims add an ephemeral X25519 agreement so the 6-digit code alone cannot
 * decrypt captured traffic offline.
 */
const val WEREAD_PAIR_SCHEME = "folio-pair"
const val WEREAD_PAIR_VERSION = "v1"
const val WEREAD_PAIR_SERVICE_TYPE = "_folio-pair._tcp"
const val WEREAD_PAIR_INFO_PATH = "/pair/info"
const val WEREAD_PAIR_CLAIM_PATH = "/pair/claim"
const val WEREAD_PAIR_ALG = "AES-256-GCM"
private const val WEREAD_PAIR_HKDF_INFO = "folio-pair-v1 aes-256-gcm"
private const val WEREAD_PAIR_MAX_REPLY_BYTES = 64 * 1024
private const val WEREAD_PAIR_DEFAULT_TIMEOUT_MS = 6_000

/**
 * The decoded QR payload `folio-pair://v1?addr=...&id=...&code=...&exp=...`.
 * It never carries the WeRead cookie. `toString` omits the one-time token so
 * the value can never leak into a log line by accident.
 */
data class WereadPairPayload(
    val addr: String,
    val id: String,
    val code: String,
    val exp: Long,
) {
    override fun toString(): String = "WereadPairPayload(addr=$addr, exp=$exp)"

    fun isExpired(nowMillis: Long): Boolean = exp > 0 && exp <= nowMillis / 1000
}

/** Parse a scanned or pasted pairing payload; null when any field is malformed. */
fun parseWereadPairPayload(raw: String): WereadPairPayload? {
    val text = raw.trim()
    val prefix = "$WEREAD_PAIR_SCHEME://$WEREAD_PAIR_VERSION?"
    if (!text.startsWith(prefix)) return null
    val params = HashMap<String, String>()
    for (part in text.substring(prefix.length).split('&')) {
        if (part.isEmpty()) return null
        val eq = part.indexOf('=')
        if (eq <= 0) return null
        val key = part.substring(0, eq)
        if (key != "addr" && key != "id" && key != "code" && key != "exp") return null
        if (params.containsKey(key)) return null
        params[key] = part.substring(eq + 1)
    }
    val addr = params["addr"] ?: return null
    val id = params["id"]?.lowercase() ?: return null
    val code = params["code"] ?: return null
    val exp = params["exp"]?.toLongOrNull() ?: return null
    if (!isValidWereadPairAddress(addr)) return null
    if (!isValidWereadPairToken(id)) return null
    if (!isValidWereadPairCode(code)) return null
    if (exp <= 0) return null
    return WereadPairPayload(addr, id, code, exp)
}

/** True for a dotted-quad IPv4 address with an explicit port, e.g. 192.168.1.24:54321. */
fun isValidWereadPairAddress(addr: String): Boolean {
    if (addr.isEmpty() || addr.length > 64) return false
    if (addr.any { it.isWhitespace() || it == '/' || it == '@' || it == '?' || it == '#' || it == '\\' }) return false
    val sep = addr.indexOf(':')
    if (sep <= 0 || sep != addr.lastIndexOf(':')) return false
    val host = addr.substring(0, sep)
    val port = addr.substring(sep + 1).toIntOrNull() ?: return false
    if (port !in 1..65535) return false
    val octets = host.split('.')
    if (octets.size != 4) return false
    return octets.all { octet ->
        octet.isNotEmpty() && octet.length <= 3 && octet.all { it in '0'..'9' } &&
            octet.toInt() in 0..255 && (octet.length == 1 || !octet.startsWith("0"))
    }
}

private fun isValidWereadPairToken(id: String): Boolean =
    id.length == 32 && id.all { it in '0'..'9' || it in 'a'..'f' }

private fun isValidWereadPairCode(code: String): Boolean =
    code.length == 6 && code.all { it in '0'..'9' }

data class WereadPairHttpReply(val statusCode: Int, val body: String)

/** Network seam so unit tests drive every status code without a socket. */
interface WereadPairTransport {
    fun get(url: String): WereadPairHttpReply
    fun post(url: String, body: String): WereadPairHttpReply
}

class UrlConnectionPairTransport(
    private val timeoutMs: Int = WEREAD_PAIR_DEFAULT_TIMEOUT_MS,
) : WereadPairTransport {
    override fun get(url: String): WereadPairHttpReply = request("GET", url, null)

    override fun post(url: String, body: String): WereadPairHttpReply = request("POST", url, body)

    private fun request(method: String, url: String, body: String?): WereadPairHttpReply {
        val connection = try {
            (URL(url).openConnection() as HttpURLConnection).apply {
                requestMethod = method
                connectTimeout = timeoutMs
                readTimeout = timeoutMs
                instanceFollowRedirects = false
                setRequestProperty("Cache-Control", "no-store")
            }
        } catch (_: Exception) {
            throw WereadPairException.Network()
        }
        try {
            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                connection.outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
            }
            val status = connection.responseCode
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.use { input ->
                val out = ByteArrayOutputStream()
                val buffer = ByteArray(4096)
                var total = 0
                while (true) {
                    val read = input.read(buffer)
                    if (read <= 0) break
                    total += read
                    if (total > WEREAD_PAIR_MAX_REPLY_BYTES) throw WereadPairException.BadResponse()
                    out.write(buffer, 0, read)
                }
                out.toString(Charsets.UTF_8.name())
            }.orEmpty()
            return WereadPairHttpReply(status, text)
        } catch (e: WereadPairException) {
            throw e
        } catch (_: IOException) {
            throw WereadPairException.Network()
        } catch (_: Exception) {
            throw WereadPairException.Network()
        } finally {
            connection.disconnect()
        }
    }
}

enum class WereadPairErrorKind {
    NETWORK,
    BAD_RESPONSE,
    INVALID_PAYLOAD,
    WRONG_CODE,
    REVOKED,
    EXPIRED,
    BAD_REQUEST,
    NOT_LOGGED_IN,
}

/** Transport failures carry no message so request data can never ride along. */
sealed class WereadPairException(val kind: WereadPairErrorKind) : Exception() {
    class Network : WereadPairException(WereadPairErrorKind.NETWORK)
    class BadResponse : WereadPairException(WereadPairErrorKind.BAD_RESPONSE)
}

data class WereadPairInfo(val expiresAt: Long, val device: String)

sealed class WereadPairPrecheckResult {
    data class Ready(val info: WereadPairInfo) : WereadPairPrecheckResult()
    data class Failure(val error: WereadPairErrorKind) : WereadPairPrecheckResult()
}

sealed class WereadPairClaimResult {
    data class Success(val cookie: String) : WereadPairClaimResult() {
        override fun toString(): String = "WereadPairClaimResult.Success(cookie=<redacted>)"
    }

    data class Failure(val error: WereadPairErrorKind, val attemptsLeft: Int = 0) : WereadPairClaimResult()
}

/**
 * Talks to the Mac's ephemeral pairing port: `GET /pair/info` before claiming
 * and `POST /pair/claim` to receive the AES-256-GCM sealed cookie. The cookie,
 * token, code and decrypted plaintext are never logged or placed in errors.
 */
class WereadPairingClient(
    private val transport: WereadPairTransport = UrlConnectionPairTransport(),
    private val now: () -> Long = { System.currentTimeMillis() },
    private val nonceGenerator: () -> String = ::randomWereadPairNonce,
    private val ephemeralKeyGenerator: () -> ByteArray = ::randomWereadPairPrivateKey,
) {
    fun precheck(addr: String): WereadPairPrecheckResult {
        if (!isValidWereadPairAddress(addr)) {
            return WereadPairPrecheckResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        }
        return try {
            val reply = transport.get("http://$addr$WEREAD_PAIR_INFO_PATH")
            when (reply.statusCode) {
                200 -> parsePrecheck(reply.body)
                410 -> WereadPairPrecheckResult.Failure(WereadPairErrorKind.EXPIRED)
                429 -> WereadPairPrecheckResult.Failure(WereadPairErrorKind.REVOKED)
                else -> WereadPairPrecheckResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
            }
        } catch (e: WereadPairException) {
            WereadPairPrecheckResult.Failure(e.kind)
        } catch (_: Exception) {
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        }
    }

    private fun parsePrecheck(body: String): WereadPairPrecheckResult {
        val json = JSONObject(body)
        if (!json.optBoolean("ok") || json.optString("app") != "folio" || json.optInt("version") != 1) {
            return WereadPairPrecheckResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        }
        if (!json.optBoolean("loggedIn", true)) {
            return WereadPairPrecheckResult.Failure(WereadPairErrorKind.NOT_LOGGED_IN)
        }
        val expiresAt = json.optLong("expiresAt", 0L)
        if (expiresAt in 1..(now() / 1000)) {
            return WereadPairPrecheckResult.Failure(WereadPairErrorKind.EXPIRED)
        }
        return WereadPairPrecheckResult.Ready(WereadPairInfo(expiresAt, json.optString("device", "Mac")))
    }

    /** Claim with a scanned payload; the 128-bit token authenticates the session. */
    fun claim(payload: WereadPairPayload): WereadPairClaimResult =
        claimWith(payload.addr, payload.id, payload.code, payload.exp)

    /** Manual entry knows only the address and 6-digit code; it sends a fresh X25519 public key. */
    fun claimManual(addr: String, code: String): WereadPairClaimResult =
        claimWith(addr, "", code, 0L)

    private fun claimWith(addr: String, id: String, code: String, exp: Long): WereadPairClaimResult {
        if (!isValidWereadPairAddress(addr)) return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        if (!isValidWereadPairCode(code)) return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        if (id.isNotEmpty() && !isValidWereadPairToken(id)) {
            return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        }
        if (exp > 0 && exp <= now() / 1000) return WereadPairClaimResult.Failure(WereadPairErrorKind.EXPIRED)
        val manual = id.isEmpty()
        val clientPrivate = if (manual) ephemeralKeyGenerator() else null
        if (clientPrivate != null && clientPrivate.size != 32) {
            return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        }
        val json = JSONObject()
            .put("id", id)
            .put("code", code)
            .put("nonce", nonceGenerator())
        if (clientPrivate != null) {
            val publicKey = wereadPairX25519PublicKey(clientPrivate)
                ?: return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
            json.put("pub", WereadPairBase64Url.encode(publicKey))
        }
        val body = json.toString()
        return try {
            val reply = transport.post("http://$addr$WEREAD_PAIR_CLAIM_PATH", body)
            when (reply.statusCode) {
                200 -> parseClaim(reply.body, code, id, clientPrivate)
                400 -> WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_REQUEST)
                403 -> {
                    val left = try {
                        JSONObject(reply.body).optInt("attemptsLeft", 0)
                    } catch (_: Exception) {
                        0
                    }
                    WereadPairClaimResult.Failure(WereadPairErrorKind.WRONG_CODE, left)
                }
                410 -> WereadPairClaimResult.Failure(WereadPairErrorKind.EXPIRED)
                429 -> WereadPairClaimResult.Failure(WereadPairErrorKind.REVOKED)
                else -> WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
            }
        } catch (e: WereadPairException) {
            WereadPairClaimResult.Failure(e.kind)
        } catch (_: Exception) {
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        }
    }

    private fun parseClaim(body: String, code: String, id: String, clientPrivate: ByteArray?): WereadPairClaimResult {
        val json = JSONObject(body)
        if (!json.optBoolean("ok")) return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        val cookie = if (id.isEmpty()) {
            openWereadPairManualClaim(
                alg = json.optString("alg"),
                saltB64 = json.optString("salt"),
                ivB64 = json.optString("iv"),
                ctB64 = json.optString("ct"),
                code = code,
                clientPrivate = clientPrivate,
                serverPubB64 = json.optString("spub"),
            )
        } else {
            openWereadPairClaim(
                alg = json.optString("alg"),
                saltB64 = json.optString("salt"),
                ivB64 = json.optString("iv"),
                ctB64 = json.optString("ct"),
                code = code,
                token = id,
            )
        } ?: return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        if (cookie.isEmpty()) return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        return WereadPairClaimResult.Success(cookie)
    }
}

private fun randomWereadPairNonce(): String {
    val bytes = ByteArray(16)
    SecureRandom().nextBytes(bytes)
    return WereadPairBase64Url.encode(bytes)
}

private fun randomWereadPairPrivateKey(): ByteArray {
    val bytes = ByteArray(32)
    SecureRandom().nextBytes(bytes)
    return bytes
}

/** Raw URL-safe base64 without padding, matching Go's base64.RawURLEncoding. */
internal object WereadPairBase64Url {
    private const val ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
    private val LOOKUP = IntArray(128) { -1 }.also { table ->
        for (i in ALPHABET.indices) table[ALPHABET[i].code] = i
    }

    fun encode(bytes: ByteArray): String {
        val out = StringBuilder((bytes.size * 4 + 2) / 3)
        var i = 0
        while (i + 3 <= bytes.size) {
            val n = ((bytes[i].toInt() and 0xff) shl 16) or
                ((bytes[i + 1].toInt() and 0xff) shl 8) or
                (bytes[i + 2].toInt() and 0xff)
            out.append(ALPHABET[(n ushr 18) and 63])
            out.append(ALPHABET[(n ushr 12) and 63])
            out.append(ALPHABET[(n ushr 6) and 63])
            out.append(ALPHABET[n and 63])
            i += 3
        }
        val rest = bytes.size - i
        if (rest == 1) {
            val n = (bytes[i].toInt() and 0xff) shl 16
            out.append(ALPHABET[(n ushr 18) and 63])
            out.append(ALPHABET[(n ushr 12) and 63])
        } else if (rest == 2) {
            val n = ((bytes[i].toInt() and 0xff) shl 16) or ((bytes[i + 1].toInt() and 0xff) shl 8)
            out.append(ALPHABET[(n ushr 18) and 63])
            out.append(ALPHABET[(n ushr 12) and 63])
            out.append(ALPHABET[(n ushr 6) and 63])
        }
        return out.toString()
    }

    fun decode(text: String): ByteArray? {
        if (text.isEmpty()) return ByteArray(0)
        if (text.length % 4 == 1) return null
        val out = ByteArrayOutputStream(text.length * 3 / 4)
        var buffer = 0
        var bits = 0
        for (ch in text) {
            val value = if (ch.code < 128) LOOKUP[ch.code] else -1
            if (value < 0) return null
            buffer = (buffer shl 6) or value
            bits += 6
            if (bits >= 8) {
                bits -= 8
                out.write((buffer ushr bits) and 0xff)
            }
        }
        // Any leftover bits must be zero padding for a canonical encoding.
        if (bits > 0 && (buffer and ((1 shl bits) - 1)) != 0) return null
        return out.toByteArray()
    }
}

/** RFC 5869 HKDF with HMAC-SHA256. */
internal fun wereadPairHkdfSha256(ikm: ByteArray, salt: ByteArray, info: ByteArray, length: Int): ByteArray {
    val extract = Mac.getInstance("HmacSHA256")
    extract.init(SecretKeySpec(salt, "HmacSHA256"))
    val prk = extract.doFinal(ikm)
    val expand = Mac.getInstance("HmacSHA256")
    expand.init(SecretKeySpec(prk, "HmacSHA256"))
    val out = ByteArrayOutputStream(length)
    var previous = ByteArray(0)
    var counter = 1
    while (out.size() < length) {
        if (counter > 255) return ByteArray(0)
        expand.reset()
        expand.update(previous)
        expand.update(info)
        expand.update(counter.toByte())
        previous = expand.doFinal()
        out.write(previous)
        counter++
    }
    return out.toByteArray().copyOf(length)
}

/**
 * Decrypt a scanned-payload claim response. The key is HKDF-SHA256 over
 * `code:token` with the fresh salt, the IV is 12 bytes and the token is the
 * GCM additional data.
 */
internal fun openWereadPairClaim(
    alg: String,
    saltB64: String,
    ivB64: String,
    ctB64: String,
    code: String,
    token: String,
): String? = openWereadPairCipher(alg, saltB64, ivB64, ctB64, "$code:$token", token)

/**
 * Decrypt a manual-entry claim response. The client private key and the
 * server's `spub` produce the X25519 shared secret; HKDF-SHA256 mixes
 * `code:base64url(shared)` with the fresh salt, and there is no GCM AAD.
 */
internal fun openWereadPairManualClaim(
    alg: String,
    saltB64: String,
    ivB64: String,
    ctB64: String,
    code: String,
    clientPrivate: ByteArray?,
    serverPubB64: String,
): String? {
    if (clientPrivate == null || clientPrivate.size != 32) return null
    val serverPub = WereadPairBase64Url.decode(serverPubB64) ?: return null
    if (serverPub.size != 32) return null
    val shared = wereadPairX25519(clientPrivate, serverPub) ?: return null
    if (shared.all { it == 0.toByte() }) return null
    val ikm = "$code:${WereadPairBase64Url.encode(shared)}"
    return openWereadPairCipher(alg, saltB64, ivB64, ctB64, ikm, "")
}

private fun openWereadPairCipher(
    alg: String,
    saltB64: String,
    ivB64: String,
    ctB64: String,
    ikm: String,
    aad: String,
): String? {
    if (alg != WEREAD_PAIR_ALG) return null
    val salt = WereadPairBase64Url.decode(saltB64) ?: return null
    val iv = WereadPairBase64Url.decode(ivB64) ?: return null
    val ct = WereadPairBase64Url.decode(ctB64) ?: return null
    if (salt.size != 16 || iv.size != 12 || ct.isEmpty()) return null
    return try {
        val key = wereadPairHkdfSha256(
            ikm = ikm.toByteArray(Charsets.UTF_8),
            salt = salt,
            info = WEREAD_PAIR_HKDF_INFO.toByteArray(Charsets.UTF_8),
            length = 32,
        )
        if (key.size != 32) return null
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, iv))
        if (aad.isNotEmpty()) cipher.updateAAD(aad.toByteArray(Charsets.UTF_8))
        String(cipher.doFinal(ct), Charsets.UTF_8)
    } catch (_: Exception) {
        null
    }
}

private val WEREAD_PAIR_X25519_P: BigInteger = BigInteger.ONE.shiftLeft(255).subtract(BigInteger.valueOf(19))
private val WEREAD_PAIR_X25519_A24: BigInteger = BigInteger.valueOf(121665)
private val WEREAD_PAIR_X25519_BASE_POINT: ByteArray = ByteArray(32).also { it[0] = 9 }

/** X25519 public key for a 32-byte private scalar; null for malformed input. */
internal fun wereadPairX25519PublicKey(privateKey: ByteArray): ByteArray? =
    wereadPairX25519(privateKey, WEREAD_PAIR_X25519_BASE_POINT)

/**
 * RFC 7748 X25519 scalar multiplication. A pure BigInteger implementation
 * keeps pairing working on minSdk 24 where platform X25519 is not guaranteed.
 */
internal fun wereadPairX25519(scalar: ByteArray, uCoordinate: ByteArray): ByteArray? {
    if (scalar.size != 32 || uCoordinate.size != 32) return null
    val k = scalar.copyOf()
    k[0] = (k[0].toInt() and 248).toByte()
    k[31] = ((k[31].toInt() and 127) or 64).toByte()
    val uCopy = uCoordinate.copyOf()
    uCopy[31] = (uCopy[31].toInt() and 127).toByte()
    val x1 = wereadPairDecodeLittleEndian(uCopy)
    var x2 = BigInteger.ONE
    var z2 = BigInteger.ZERO
    var x3 = x1
    var z3 = BigInteger.ONE
    var swap = 0
    for (t in 254 downTo 0) {
        val kt = (k[t ushr 3].toInt() ushr (t and 7)) and 1
        swap = swap xor kt
        if (swap == 1) {
            val tx = x2; x2 = x3; x3 = tx
            val tz = z2; z2 = z3; z3 = tz
        }
        swap = kt
        val a = x2.add(z2).mod(WEREAD_PAIR_X25519_P)
        val aa = a.multiply(a).mod(WEREAD_PAIR_X25519_P)
        val b = x2.subtract(z2).mod(WEREAD_PAIR_X25519_P)
        val bb = b.multiply(b).mod(WEREAD_PAIR_X25519_P)
        val e = aa.subtract(bb).mod(WEREAD_PAIR_X25519_P)
        val c = x3.add(z3).mod(WEREAD_PAIR_X25519_P)
        val d = x3.subtract(z3).mod(WEREAD_PAIR_X25519_P)
        val da = d.multiply(a).mod(WEREAD_PAIR_X25519_P)
        val cb = c.multiply(b).mod(WEREAD_PAIR_X25519_P)
        val sum = da.add(cb).mod(WEREAD_PAIR_X25519_P)
        val diff = da.subtract(cb).mod(WEREAD_PAIR_X25519_P)
        x3 = sum.multiply(sum).mod(WEREAD_PAIR_X25519_P)
        z3 = x1.multiply(diff.multiply(diff).mod(WEREAD_PAIR_X25519_P)).mod(WEREAD_PAIR_X25519_P)
        x2 = aa.multiply(bb).mod(WEREAD_PAIR_X25519_P)
        z2 = e.multiply(aa.add(WEREAD_PAIR_X25519_A24.multiply(e))).mod(WEREAD_PAIR_X25519_P)
    }
    if (swap == 1) {
        val tx = x2; x2 = x3; x3 = tx
        val tz = z2; z2 = z3; z3 = tz
    }
    val inverse = z2.modPow(WEREAD_PAIR_X25519_P.subtract(BigInteger.valueOf(2)), WEREAD_PAIR_X25519_P)
    val result = x2.multiply(inverse).mod(WEREAD_PAIR_X25519_P)
    return wereadPairEncodeLittleEndian(result)
}

private fun wereadPairDecodeLittleEndian(bytes: ByteArray): BigInteger {
    val bigEndian = ByteArray(bytes.size)
    for (i in bytes.indices) bigEndian[bytes.size - 1 - i] = bytes[i]
    return BigInteger(1, bigEndian)
}

private fun wereadPairEncodeLittleEndian(value: BigInteger): ByteArray {
    var v = value
    val out = ByteArray(32)
    val mask = BigInteger.valueOf(255)
    for (i in 0 until 32) {
        out[i] = v.and(mask).toByte()
        v = v.shiftRight(8)
    }
    return out
}
