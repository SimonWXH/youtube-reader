package com.simon.youtubereader.data

import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Payload parsing, LAN claim request, AES-GCM unsealing and error mapping. */
class WereadPairingClientTest {

    private val fakeCookie = "session=fake-client-cookie; demo-vid=1001; demo-skey=demo-skey-1"

    private class FakeTransport(
        private val getReply: (String) -> WereadPairHttpReply = { WereadPairHttpReply(404, "") },
        private val postReply: (String, String) -> WereadPairHttpReply = { _, _ -> WereadPairHttpReply(404, "") },
    ) : WereadPairTransport {
        val gets = mutableListOf<String>()
        val posts = mutableListOf<Pair<String, String>>()

        override fun get(url: String): WereadPairHttpReply {
            gets += url
            return getReply(url)
        }

        override fun post(url: String, body: String): WereadPairHttpReply {
            posts += url to body
            return postReply(url, body)
        }
    }

    private fun saltBytes() = ByteArray(16) { it.toByte() }
    private fun ivBytes() = ByteArray(12) { (10 + it).toByte() }

    private val saltB64 = WereadPairBase64Url.encode(saltBytes())
    private val ivB64 = WereadPairBase64Url.encode(ivBytes())

    // Cross-language vector produced by an independent Go implementation of
    // the same HKDF + AES-GCM framing (fake cookie and fake token only).
    private val vectorToken = "aaaaaaaabbbbbbbbccccccccdddddddd"
    private val vectorCookie = "session=fake-qr-cookie; demo-vid=2002; demo-skey=demo-skey-2"
    private val vectorCt = "ezdhinFpgzH01CxtZzJb9DcwFPCgtRZGEAehjH7HuLAath9DKv8zgZYbdsiGJzSu3qKVWwnel5LkpmC95gE9M8iD5BTpkQpoGRO_jA"

    @Test
    fun parsePayloadAcceptsCompleteLinkAndRejectsMalformedOnes() {
        val raw = "folio-pair://v1?addr=192.168.1.24:54321&id=$vectorToken&code=839204&exp=1700000120"
        val parsed = parseWereadPairPayload(raw)
        assertNotNull(parsed)
        assertEquals("192.168.1.24:54321", parsed!!.addr)
        assertEquals(vectorToken, parsed.id)
        assertEquals("839204", parsed.code)
        assertEquals(1700000120L, parsed.exp)
        assertFalse(parsed.toString().contains(vectorToken))

        // Wrong scheme/version, missing fields, bad address/token/code/expiry.
        val invalid = listOf(
            "https://example.invalid/v1?addr=192.168.1.24:54321&id=$vectorToken&code=839204&exp=1700000120",
            "folio-pair://v2?addr=192.168.1.24:54321&id=$vectorToken&code=839204&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24:54321&code=839204&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24&id=$vectorToken&code=839204&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24:99999&id=$vectorToken&code=839204&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24:54321&id=short&code=839204&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24:54321&id=$vectorToken&code=83920x&exp=1700000120",
            "folio-pair://v1?addr=192.168.1.24:54321&id=$vectorToken&code=839204&exp=soon",
            "folio-pair://v1?addr=192.168.1.24:54321&id=$vectorToken&code=839204&exp=1700000120&extra=1",
            "",
        )
        invalid.forEach { assertNull("should reject $it", parseWereadPairPayload(it)) }
    }

    @Test
    fun addressValidationAcceptsLanIPv4AndRejectsJunk() {
        assertTrue(isValidWereadPairAddress("192.168.1.24:54321"))
        assertTrue(isValidWereadPairAddress("10.0.0.5:1"))
        assertTrue(isValidWereadPairAddress("127.0.0.1:65535"))
        listOf(
            "192.168.1.24",
            "192.168.1.24:0",
            "192.168.1.24:65536",
            "192.168.1:54321",
            "256.1.1.1:1234",
            "192.168.01.2:1234",
            "http://192.168.1.2:1234",
            "192.168.1.2:1234/path",
            "192.168.1.2:1234\n",
            "localhost:1234",
        ).forEach { assertFalse("should reject $it", isValidWereadPairAddress(it)) }
    }

    @Test
    fun claimDecryptsCrossLanguageVectorAndPostsTokenCodeNonce() {
        val cookie = "session=fake-cookie; demo-skey=demo-skey-1"
        assertEquals("vector fixture must stay fake", true, vectorCookie.contains("fake-qr-cookie"))
        val transport = FakeTransport(postReply = { _, _ ->
            WereadPairHttpReply(
                200,
                """{"ok":true,"alg":"AES-256-GCM","salt":"$saltB64","iv":"$ivB64","ct":"$vectorCt"}""",
            )
        })
        val client = WereadPairingClient(transport, now = { 1_700_000_000_000L }, nonceGenerator = { "fixed-nonce" })
        val payload = WereadPairPayload("192.168.1.24:54321", vectorToken, "839204", 1700000120L)

        val result = client.claim(payload)

        assertTrue("unexpected $result", result is WereadPairClaimResult.Success)
        assertEquals(vectorCookie, (result as WereadPairClaimResult.Success).cookie)
        assertEquals(listOf("http://192.168.1.24:54321/pair/claim"), transport.posts.map { it.first })
        val body = transport.posts.single().second
        assertTrue(body.contains("\"code\":\"839204\""))
        assertTrue(body.contains("\"id\":\"$vectorToken\""))
        assertTrue(body.contains("\"nonce\":\"fixed-nonce\""))
        assertFalse(body.contains("cookie"))
        assertFalse(result.toString().contains(vectorCookie))
    }

    @Test
    fun manualClaimUsesEphemeralX25519AndDecryptsCrossLanguageVector() {
        val alicePriv = hex("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a")
        val alicePub = hex("8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a")
        val bobPub = hex("de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f")
        val bobPubB64 = WereadPairBase64Url.encode(bobPub)
        val manualCt = WereadPairBase64Url.encode(
            intArrayOf(
                53, 101, 115, 141, 95, 211, 138, 38, 162, 245, 117, 156, 60, 177, 148, 113,
                69, 66, 28, 170, 209, 135, 74, 182, 81, 39, 10, 29, 132, 206, 17, 15,
                149, 250, 4, 144, 167, 110, 155, 56, 40, 79,
            ).map { it.toByte() }.toByteArray(),
        )
        val transport = FakeTransport(postReply = { _, _ ->
            WereadPairHttpReply(
                200,
                """{"ok":true,"alg":"AES-256-GCM","salt":"$saltB64","iv":"$ivB64","ct":"$manualCt","spub":"$bobPubB64"}""",
            )
        })
        val client = WereadPairingClient(
            transport,
            now = { 1_700_000_000_000L },
            nonceGenerator = { "n" },
            ephemeralKeyGenerator = { alicePriv },
        )

        val result = client.claimManual("192.168.1.24:54321", "839204")

        assertTrue("unexpected $result", result is WereadPairClaimResult.Success)
        assertEquals("manual-cookie=fake; demo=1", (result as WereadPairClaimResult.Success).cookie)
        val bodyText = transport.posts.single().second
        val body = JSONObject(bodyText)
        assertEquals("", body.getString("id"))
        assertEquals("839204", body.getString("code"))
        assertEquals(WereadPairBase64Url.encode(alicePub), body.getString("pub"))
        assertFalse(bodyText.contains("cookie"))

        // A response without the server ephemeral key or with a different key
        // fails closed instead of falling back to a code-only key.
        fun manualClient(serverPub: String?, ct: String = manualCt) = WereadPairingClient(
            FakeTransport(postReply = { _, _ ->
                val spubField = if (serverPub == null) "" else ",\"spub\":\"$serverPub\""
                WereadPairHttpReply(
                    200,
                    """{"ok":true,"alg":"AES-256-GCM","salt":"$saltB64","iv":"$ivB64","ct":"$ct"$spubField}""",
                )
            }),
            now = { 1_700_000_000_000L },
            nonceGenerator = { "n" },
            ephemeralKeyGenerator = { alicePriv },
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            manualClient(null).claimManual("192.168.1.24:54321", "839204"),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            manualClient(WereadPairBase64Url.encode(alicePub)).claimManual("192.168.1.24:54321", "839204"),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            manualClient(bobPubB64, ct = WereadPairBase64Url.encode(ByteArray(42) { 1 }))
                .claimManual("192.168.1.24:54321", "839204"),
        )
        // The old code-only derivation cannot open the manual vector.
        assertNull(openWereadPairClaim("AES-256-GCM", saltB64, ivB64, manualCt, "839204", ""))
        assertNull(
            openWereadPairManualClaim(
                "AES-256-GCM", saltB64, ivB64, manualCt, "839204",
                clientPrivate = alicePriv, serverPubB64 = WereadPairBase64Url.encode(alicePub),
            ),
        )
        assertNull(
            openWereadPairManualClaim(
                "AES-256-GCM", saltB64, ivB64, manualCt, "839204",
                clientPrivate = null, serverPubB64 = bobPubB64,
            ),
        )
    }

    @Test
    fun x25519MatchesRfc7748VectorsAndKeyAgreement() {
        assertArrayEquals(
            hex("c3da55379de9c6908e94ea4df28d084f32eccf03491c71f754b4075577a28552"),
            wereadPairX25519(
                hex("a546e36bf0527c9d3b16154b82465edd62144c0ac1fc5a18506a2244ba449ac4"),
                hex("e6db6867583030db3594c1a424b15f7c726624ec26b3353b10a903a6d0ab1c4c"),
            ),
        )
        assertArrayEquals(
            hex("95cbde9476e8907d7aade45cb4b873f88b595a68799fa152e6f8f7647aac7957"),
            wereadPairX25519(
                hex("4b66e9d4d1b4673c5ad22691957d6af5c11b6421e0ea01d42ca4169e7918ba0d"),
                hex("e5210f12786811d3f4b7959d0538ae2c31dbe7106fc03c3efc4cd549c715a493"),
            ),
        )
        val alicePriv = hex("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a")
        val bobPriv = hex("5dab087e624a8a4b79e17f8b83800ee66f3bb1292618b6fd1c2f8b27ff88e0eb")
        val alicePub = wereadPairX25519PublicKey(alicePriv)!!
        val bobPub = wereadPairX25519PublicKey(bobPriv)!!
        assertArrayEquals(hex("8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a"), alicePub)
        assertArrayEquals(hex("de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f"), bobPub)
        val shared = hex("4a5d9d5ba4ce2de1728e3bf480350f25e07e21c947d19e3376f09b3c1e161742")
        assertArrayEquals(shared, wereadPairX25519(alicePriv, bobPub))
        assertArrayEquals(shared, wereadPairX25519(bobPriv, alicePub))
        assertNull(wereadPairX25519(ByteArray(31), ByteArray(32)))
    }

    @Test
    fun claimMapsStatusesIntoErrorKinds() {
        val payload = WereadPairPayload("192.168.1.24:54321", vectorToken, "839204", 1700000120L)
        fun clientFor(status: Int, body: String = "{}"): WereadPairingClient {
            val transport = FakeTransport(postReply = { _, _ -> WereadPairHttpReply(status, body) })
            return WereadPairingClient(transport, now = { 1_700_000_000_000L }, nonceGenerator = { "n" })
        }
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_REQUEST),
            clientFor(400).claim(payload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.WRONG_CODE, 3),
            clientFor(403, """{"ok":false,"error":"wrong_code","attemptsLeft":3}""").claim(payload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.EXPIRED),
            clientFor(410, """{"ok":false,"error":"gone"}""").claim(payload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.REVOKED),
            clientFor(429, """{"ok":false,"error":"too_many_attempts"}""").claim(payload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            clientFor(500, "oops").claim(payload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            clientFor(200, "not json").claim(payload),
        )
    }

    @Test
    fun networkFailureMapsToNetworkWithoutLeakingSecrets() {
        val payload = WereadPairPayload("192.168.1.24:54321", vectorToken, "839204", 1700000120L)
        val transport = object : WereadPairTransport {
            override fun get(url: String): WereadPairHttpReply = throw WereadPairException.Network()
            override fun post(url: String, body: String): WereadPairHttpReply = throw WereadPairException.Network()
        }
        val client = WereadPairingClient(transport, now = { 1_700_000_000_000L }, nonceGenerator = { "n" })
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.NETWORK),
            client.claim(payload),
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.NETWORK),
            client.precheck("192.168.1.24:54321"),
        )
    }

    @Test
    fun tamperedOrWrongKeyCiphertextFailsClosed() {
        val wrongSalt = WereadPairBase64Url.encode(ByteArray(16) { (it + 1).toByte() })
        val cases = listOf(
            Triple("none", saltB64, vectorCt),
            Triple("AES-256-GCM", wrongSalt, vectorCt),
            Triple("AES-256-GCM", saltB64, vectorCt.dropLast(1) + "X"),
            Triple("AES-256-GCM", "not-base64!", vectorCt),
            Triple("AES-256-GCM", saltB64, "AAAA"),
        )
        for ((alg, salt, ct) in cases) {
            val transport = FakeTransport(postReply = { _, _ ->
                WereadPairHttpReply(200, """{"ok":true,"alg":"$alg","salt":"$salt","iv":"$ivB64","ct":"$ct"}""")
            })
            val client = WereadPairingClient(transport, now = { 1_700_000_000_000L }, nonceGenerator = { "n" })
            val result = client.claim(WereadPairPayload("192.168.1.24:54321", vectorToken, "839204", 1700000120L))
            assertEquals(
                WereadPairClaimResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
                result,
            )
            assertFalse(result.toString().contains("cookie"))
            assertFalse(result.toString().contains(vectorCookie))
        }
        assertNull(openWereadPairClaim("AES-256-GCM", saltB64, ivB64, vectorCt, "839205", vectorToken))
        assertNull(openWereadPairClaim("AES-256-GCM", saltB64, ivB64, vectorCt, "839204", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaab"))
    }

    @Test
    fun precheckMapsReadyLoggedOutExpiredAndBadServer() {
        fun clientFor(status: Int, body: String): WereadPairingClient =
            WereadPairingClient(
                FakeTransport(getReply = { WereadPairHttpReply(status, body) }),
                now = { 1_700_000_000_000L },
            )
        val ready = clientFor(200, """{"ok":true,"app":"folio","version":1,"expiresAt":1700000120,"device":"Mac","loggedIn":true}""")
            .precheck("192.168.1.24:54321")
        assertTrue(ready is WereadPairPrecheckResult.Ready)
        assertEquals("Mac", (ready as WereadPairPrecheckResult.Ready).info.device)
        assertEquals(1700000120L, ready.info.expiresAt)

        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.NOT_LOGGED_IN),
            clientFor(200, """{"ok":true,"app":"folio","version":1,"expiresAt":1700000120,"loggedIn":false}""")
                .precheck("192.168.1.24:54321"),
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.EXPIRED),
            clientFor(410, """{"ok":false,"error":"gone"}""").precheck("192.168.1.24:54321"),
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            clientFor(200, """{"ok":true,"app":"other","version":1}""").precheck("192.168.1.24:54321"),
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.BAD_RESPONSE),
            clientFor(200, "garbage").precheck("192.168.1.24:54321"),
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD),
            clientFor(200, "{}").precheck("not-an-address"),
        )
        // An already expired server answer stops before claiming.
        val expiredClock = WereadPairingClient(
            FakeTransport(getReply = { WereadPairHttpReply(200, """{"ok":true,"app":"folio","version":1,"expiresAt":1700000000,"device":"Mac"}""") }),
            now = { 1_700_000_000_500L },
        )
        assertEquals(
            WereadPairPrecheckResult.Failure(WereadPairErrorKind.EXPIRED),
            expiredClock.precheck("192.168.1.24:54321"),
        )
    }

    @Test
    fun expiredPayloadAndInvalidInputsSkipTheNetwork() {
        val transport = FakeTransport()
        val client = WereadPairingClient(transport, now = { 1_700_000_200_000L }, nonceGenerator = { "n" })
        val expiredPayload = WereadPairPayload("192.168.1.24:54321", vectorToken, "839204", 1700000120L)
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.EXPIRED),
            client.claim(expiredPayload),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD),
            client.claimManual("bad", "839204"),
        )
        assertEquals(
            WereadPairClaimResult.Failure(WereadPairErrorKind.INVALID_PAYLOAD),
            client.claimManual("192.168.1.24:54321", "12ab"),
        )
        assertTrue(transport.posts.isEmpty())
        assertTrue(transport.gets.isEmpty())
    }

    @Test
    fun hkdfMatchesRfc5869TestVectorCaseOne() {
        val ikm = ByteArray(22) { 0x0b }
        val salt = ByteArray(13) { it.toByte() }
        val info = ByteArray(10) { (0xf0 + it).toByte() }
        val expected = hex("3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865")
        val out = wereadPairHkdfSha256(ikm, salt, info, 42)
        assertArrayEquals(expected, out)
    }

    @Test
    fun base64UrlMatchesRawUrlEncoding() {
        val bytes = ByteArray(256) { it.toByte() }
        val encoded = WereadPairBase64Url.encode(bytes)
        assertFalse(encoded.contains('='))
        assertFalse(encoded.contains('+'))
        assertFalse(encoded.contains('/'))
        assertArrayEquals(bytes, WereadPairBase64Url.decode(encoded))
        assertNull(WereadPairBase64Url.decode("A"))
        assertNull(WereadPairBase64Url.decode("****"))
        assertArrayEquals(ByteArray(0), WereadPairBase64Url.decode(""))
    }

    private fun hex(text: String): ByteArray = ByteArray(text.length / 2) { i ->
        text.substring(i * 2, i * 2 + 2).toInt(16).toByte()
    }
}
