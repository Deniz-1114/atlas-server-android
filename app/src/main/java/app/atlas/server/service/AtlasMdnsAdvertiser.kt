package app.atlas.server.service

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import app.atlas.server.BuildConfig
import app.atlas.server.data.sanitizeMdnsServiceName
import mobile.Mobile

/**
 * Advertises the running Atlas LAN server over mDNS / DNS-SD (Zeroconf) using Android's
 * built-in [NsdManager], registering both `_http._tcp.` (or `_https._tcp.`) and
 * `_webdav._tcp.` (or `_webdavs._tcp.`) so browsers, VLC, Kodi, and Infuse can discover it.
 */
class AtlasMdnsAdvertiser(
    private val context: Context,
    private val onRegisteredNameChanged: (String) -> Unit
) {
    private val lock = Any()
    private var httpListener: NsdManager.RegistrationListener? = null
    private var webdavListener: NsdManager.RegistrationListener? = null

    fun register(
        serviceName: String,
        port: Int,
        tlsEnabled: Boolean,
        authActive: Boolean,
        adminTokenActive: Boolean
    ) {
        unregister()
        val nsd = context.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager
            ?: return
        val cleanName = sanitizeMdnsServiceName(serviceName)
        val httpType = if (tlsEnabled) "_https._tcp." else "_http._tcp."
        val davType = if (tlsEnabled) "_webdavs._tcp." else "_webdav._tcp."
        val scheme = if (tlsEnabled) "https" else "http"

        val httpInfo = NsdServiceInfo().apply {
            this.serviceName = cleanName
            this.serviceType = httpType
            this.port = port
            setAttribute("app", "atlas-server")
            setAttribute("version", BuildConfig.VERSION_NAME)
            setAttribute("scheme", scheme)
            setAttribute("webdav", "/dav/")
            setAttribute("live", "/live.m3u")
            setAttribute("radio", "/radio.m3u")
            setAttribute("media", "/media.m3u")
            setAttribute("epg", "/guide.xml.gz")
            setAttribute("auth", if (authActive) "1" else "0")
            setAttribute("admin_token", if (adminTokenActive) "1" else "0")
        }

        val davInfo = NsdServiceInfo().apply {
            this.serviceName = cleanName
            this.serviceType = davType
            this.port = port
            setAttribute("path", "/dav/")
            setAttribute("app", "atlas-server")
            setAttribute("scheme", scheme)
        }

        val hListener = object : NsdManager.RegistrationListener {
            override fun onServiceRegistered(info: NsdServiceInfo) {
                val resolved = info.serviceName ?: cleanName
                runCatching { Mobile.appendLog("[MDNS] Advertised \"$resolved\" ($httpType port $port)") }
                onRegisteredNameChanged("$resolved (${httpType.trimEnd('.')})")
            }

            override fun onRegistrationFailed(info: NsdServiceInfo, errorCode: Int) {
                runCatching { Mobile.appendLog("[MDNS] Registration failed for $httpType (code $errorCode)") }
                synchronized(lock) {
                    if (httpListener === this) httpListener = null
                }
                onRegisteredNameChanged("")
            }

            override fun onServiceUnregistered(info: NsdServiceInfo) {
                onRegisteredNameChanged("")
            }

            override fun onUnregistrationFailed(info: NsdServiceInfo, errorCode: Int) {
                onRegisteredNameChanged("")
            }
        }

        val dListener = object : NsdManager.RegistrationListener {
            override fun onServiceRegistered(info: NsdServiceInfo) {
                runCatching { Mobile.appendLog("[MDNS] Advertised WebDAV \"${info.serviceName}\" ($davType port $port)") }
            }

            override fun onRegistrationFailed(info: NsdServiceInfo, errorCode: Int) {
                synchronized(lock) {
                    if (webdavListener === this) webdavListener = null
                }
            }

            override fun onServiceUnregistered(info: NsdServiceInfo) = Unit
            override fun onUnregistrationFailed(info: NsdServiceInfo, errorCode: Int) = Unit
        }

        synchronized(lock) {
            runCatching {
                nsd.registerService(httpInfo, NsdManager.PROTOCOL_DNS_SD, hListener)
                httpListener = hListener
            }.onFailure { err ->
                runCatching { Mobile.appendLog("[MDNS] Could not register $httpType: ${err.message}") }
            }
            runCatching {
                nsd.registerService(davInfo, NsdManager.PROTOCOL_DNS_SD, dListener)
                webdavListener = dListener
            }
        }
    }

    fun unregister() {
        val nsd = context.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager
        val h: NsdManager.RegistrationListener?
        val d: NsdManager.RegistrationListener?
        synchronized(lock) {
            h = httpListener
            d = webdavListener
            httpListener = null
            webdavListener = null
        }
        if (nsd != null) {
            h?.let { runCatching { nsd.unregisterService(it) } }
            d?.let { runCatching { nsd.unregisterService(it) } }
        }
        onRegisteredNameChanged("")
    }
}
