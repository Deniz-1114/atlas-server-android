package app.atlas.server.data

import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Collections

object NetworkUtils {

    private val IGNORED_PREFIXES = listOf(
        "dummy", "lo", "docker", "veth", "br-", "bridge", "vmnet", "vboxnet", "rmnet_r"
    )

    /**
     * Returns true for IPv4 addresses inside RFC 6598 CGNAT (100.64.0.0/10),
     * which Tailscale allocates for tailnet nodes.
     */
    fun isTailscaleIp(ip: String): Boolean {
        val parts = ip.split('.')
        if (parts.size != 4) return false
        val first = parts[0].toIntOrNull() ?: return false
        val second = parts[1].toIntOrNull() ?: return false
        return first == 100 && second in 64..127
    }

    fun classifyInterface(interfaceName: String, ip: String): NetworkKind {
        if (ip == "127.0.0.1") return NetworkKind.LOCALHOST
        val low = interfaceName.lowercase()
        return when {
            low.contains("tailscale") || (isTailscaleIp(ip) && (low.startsWith("tun") || low.startsWith("utun") || low.isEmpty())) ->
                NetworkKind.TAILSCALE
            low.startsWith("wlan") || low.contains("wifi") || low.startsWith("swlan") || low.startsWith("ap") ->
                NetworkKind.WIFI
            low.startsWith("eth") || low.startsWith("en") || low.startsWith("usb") ->
                NetworkKind.ETHERNET
            low.startsWith("tun") || low.startsWith("wg") || low.startsWith("ppp") ->
                NetworkKind.VPN
            isTailscaleIp(ip) -> NetworkKind.TAILSCALE
            else -> NetworkKind.OTHER
        }
    }

    private fun sortPriority(kind: NetworkKind): Int = when (kind) {
        NetworkKind.WIFI -> 0
        NetworkKind.ETHERNET -> 1
        NetworkKind.TAILSCALE -> 2
        NetworkKind.VPN -> 3
        NetworkKind.OTHER -> 4
        NetworkKind.LOCALHOST -> 5
    }

    /**
     * Collects active IPv4 addresses from Android network interfaces plus optional
     * extra IPs reported by the embedded Go server's /health endpoint.
     */
    fun collectAddresses(
        port: Int,
        includeLan: Boolean,
        extraIps: List<String> = emptyList()
    ): List<NetworkAddress> {
        val localhost = NetworkAddress(
            ip = "127.0.0.1",
            port = port,
            kind = NetworkKind.LOCALHOST,
            interfaceName = "lo"
        )
        if (!includeLan) {
            return listOf(localhost)
        }

        val byIp = LinkedHashMap<String, NetworkAddress>()

        runCatching {
            val ifaces = NetworkInterface.getNetworkInterfaces()
                ?.let { Collections.list(it) }
                .orEmpty()
            for (iface in ifaces) {
                if (!iface.isUp || iface.isLoopback) continue
                val name = iface.name.orEmpty()
                val low = name.lowercase()
                if (IGNORED_PREFIXES.any { low.startsWith(it) }) continue
                // Skip cellular carrier data interfaces when listing local server addresses
                if (low.startsWith("rmnet") || low.startsWith("ccmni")) continue

                val addrs = Collections.list(iface.inetAddresses)
                for (addr in addrs) {
                    val v4 = addr as? Inet4Address ?: continue
                    if (v4.isLoopbackAddress || v4.isLinkLocalAddress || v4.isMulticastAddress) continue
                    val ip = v4.hostAddress ?: continue
                    if (ip !in byIp) {
                        byIp[ip] = NetworkAddress(
                            ip = ip,
                            port = port,
                            kind = classifyInterface(name, ip),
                            interfaceName = name
                        )
                    }
                }
            }
        }

        for (rawIp in extraIps) {
            val ip = rawIp.trim()
            if (ip.isEmpty() || ip == "127.0.0.1" || ip == "0.0.0.0") continue
            if (ip !in byIp) {
                byIp[ip] = NetworkAddress(
                    ip = ip,
                    port = port,
                    kind = classifyInterface("", ip)
                )
            }
        }

        val sorted = byIp.values.sortedWith(
            compareBy<NetworkAddress> { sortPriority(it.kind) }.thenBy { it.ip }
        )
        return sorted + localhost
    }
}
