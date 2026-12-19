package com.simon.youtubereader.data

import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.Mac
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

/** One-time LAN pairing with the Mac client: payload parsing, claim request and AES-256-GCM unsealing. */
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

    /** Manual entry knows only the address and 6-digit code, so the listener identifies the session. */
    fun claimManual(addr: String, code: String): WereadPairClaimResult =
        claimWith(addr, "", code, 0L)

    private fun claimWith(addr: String, id: String, code: String, exp: Long): WereadPairClaimResult {
        if (!isValidWereadPairAddress(addr)) return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        if (!isValidWereadPairCode(code)) return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        if (id.isNotEmpty() && !isValidWereadPairToken(id)) {
            return WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD)
        }
        if (exp > 0 && exp <= now() / 1000) return WereadPairClaimResult.Failure(WereadPairErrorKind.EXPIRED)
        val body = JSONObject()
            .put("id", id)
            .put("code", code)
            .put("nonce", nonceGenerator())
            .toString()
        return try {
            val reply = transport.post("http://$addr$WEREAD_PAIR_CLAIM_PATH", body)
            when (reply.statusCode) {
                200 -> parseClaim(reply.body, code, id)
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

    private fun parseClaim(body: String, code: String, id: String): WereadPairClaimResult {
        val json = JSONObject(body)
        if (!json.optBoolean("ok")) return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        val cookie = openWereadPairClaim(
            alg = json.optString("alg"),
            saltB64 = json.optString("salt"),
            ivB64 = json.optString("iv"),
            ctB64 = json.optString("ct"),
            code = code,
            token = id,
        ) ?: return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        if (cookie.isEmpty()) return WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE)
        return WereadPairClaimResult.Success(cookie)
    }
}

private fun randomWereadPairNonce(): String {
    val bytes = ByteArray(16)
    SecureRandom().nextBytes(bytes)
    return WereadPairBase64Url.encode(bytes)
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
 * Decrypt a claim response. The key is HKDF-SHA256 over `code:token` with the
 * fresh salt, the IV is 12 bytes and the token is the GCM additional data.
 * Manual claims carry no token, so both derive from the code alone.
 */
internal fun openWereadPairClaim(
    alg: String,
    saltB64: String,
    ivB64: String,
    ctB64: String,
    code: String,
    token: String,
): String? {
    if (alg != WEREAD_PAIR_ALG) return null
    val salt = WereadPairBase64Url.decode(saltB64) ?: return null
    val iv = WereadPairBase64Url.decode(ivB64) ?: return null
    val ct = WereadPairBase64Url.decode(ctB64) ?: return null
    if (salt.size != 16 || iv.size != 12 || ct.isEmpty()) return null
    return try {
        val key = wereadPairHkdfSha256(
            ikm = "$code:$token".toByteArray(Charsets.UTF_8),
            salt = salt,
            info = WEREAD_PAIR_HKDF_INFO.toByteArray(Charsets.UTF_8),
            length = 32,
        )
        if (key.size != 32) return null
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, iv))
        cipher.updateAAD(token.toByteArray(Charsets.UTF_8))
        String(cipher.doFinal(ct), Charsets.UTF_8)
    } catch (_: Exception) {
        null
    }
}
