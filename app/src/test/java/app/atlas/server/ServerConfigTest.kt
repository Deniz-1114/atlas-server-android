package app.atlas.server

import app.atlas.server.data.NetworkKind
import app.atlas.server.data.NetworkUtils
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.formatUptime
import app.atlas.server.data.generateSecurePassword
import app.atlas.server.data.isValidLanCredentials
import app.atlas.server.data.isValidPort
import app.atlas.server.data.parsePort
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerConfigTest {

    @Test
    fun portValidationRespectsBounds() {
        assertFalse(isValidPort(0))
        assertFalse(isValidPort(80))
        assertFalse(isValidPort(1023))
        assertTrue(isValidPort(1024))
        assertTrue(isValidPort(8085))
        assertTrue(isValidPort(65535))
        assertFalse(isValidPort(65536))

        assertEquals(8085, parsePort(" 8085 "))
        assertNull(parsePort("abc"))
        assertNull(parsePort("443"))
        assertNull(parsePort("70000"))
    }

    @Test
    fun lanCredentialValidationMatchesRules() {
        assertTrue(isValidLanCredentials("atlas", "password123"))
        assertTrue(isValidLanCredentials("home.user_1-tv", "12345678"))
        assertFalse(isValidLanCredentials("", "password123"))
        assertFalse(isValidLanCredentials("bad user", "password123"))
        assertFalse(isValidLanCredentials("atlas", "short7"))
        assertFalse(isValidLanCredentials("atlas", "has\nnewline"))
    }

    @Test
    fun generatedPasswordIsValid() {
        val pw = generateSecurePassword(16)
        assertEquals(16, pw.length)
        assertTrue(isValidLanCredentials("atlas", pw))
    }

    @Test
    fun effectiveAuthRequiresLanEnabledAndValidCredentials() {
        val openLan = ServerSettings(bindLan = true, authEnabled = false, lanUsername = "atlas", lanPassword = "password123")
        assertFalse(openLan.effectiveAuthActive)
        assertEquals("", openLan.effectiveUsername)

        val localOnly = ServerSettings(bindLan = false, authEnabled = true, lanUsername = "atlas", lanPassword = "password123")
        assertFalse(localOnly.effectiveAuthActive)
        assertEquals("127.0.0.1", localOnly.bindHost)

        val protectedLan = ServerSettings(bindLan = true, authEnabled = true, lanUsername = " atlas ", lanPassword = "password123")
        assertTrue(protectedLan.effectiveAuthActive)
        assertEquals("0.0.0.0", protectedLan.bindHost)
        assertEquals("atlas", protectedLan.effectiveUsername)
        assertEquals("password123", protectedLan.effectivePassword)
    }

    @Test
    fun formatUptimeFormatsHoursAndDays() {
        assertEquals("00:00:00", formatUptime(-5))
        assertEquals("00:00:42", formatUptime(42))
        assertEquals("01:02:03", formatUptime(3723))
        assertEquals("2d 03:04:05", formatUptime(2 * 86_400L + 3 * 3_600L + 4 * 60L + 5L))
    }

    @Test
    fun networkClassificationDetectsTailscaleWifiEthernetLocalhost() {
        assertTrue(NetworkUtils.isTailscaleIp("100.64.0.1"))
        assertTrue(NetworkUtils.isTailscaleIp("100.127.255.254"))
        assertFalse(NetworkUtils.isTailscaleIp("100.63.0.1"))
        assertFalse(NetworkUtils.isTailscaleIp("192.168.1.10"))

        assertEquals(NetworkKind.LOCALHOST, NetworkUtils.classifyInterface("lo", "127.0.0.1"))
        assertEquals(NetworkKind.WIFI, NetworkUtils.classifyInterface("wlan0", "192.168.1.42"))
        assertEquals(NetworkKind.ETHERNET, NetworkUtils.classifyInterface("eth0", "192.168.1.50"))
        assertEquals(NetworkKind.TAILSCALE, NetworkUtils.classifyInterface("tun0", "100.87.104.11"))
        assertEquals(NetworkKind.VPN, NetworkUtils.classifyInterface("wg0", "10.8.0.2"))
    }
}
