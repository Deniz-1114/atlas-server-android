package app.atlas.server.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.FileInputStream
import java.io.IOException
import java.security.KeyStore
import java.security.cert.CertificateFactory
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

class HealthClient {

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private val httpClient = OkHttpClient.Builder()
        .connectTimeout(2, TimeUnit.SECONDS)
        .readTimeout(6, TimeUnit.SECONDS)
        .writeTimeout(2, TimeUnit.SECONDS)
        .build()

    @Volatile
    private var cachedHttpsKey: String = ""

    @Volatile
    private var cachedHttpsClient: OkHttpClient? = null

    /**
     * Queries the embedded server over loopback so Basic Auth and Admin Token are never prompted locally.
     * When HTTPS/TLS is enabled, pins loopback verification strictly to the server's persisted server.crt.
     */
    suspend fun fetchLocalHealth(
        port: Int,
        useHttps: Boolean = false,
        certFile: File? = null
    ): ServerHealth = withContext(Dispatchers.IO) {
        val scheme = if (useHttps) "https" else "http"
        val client = if (useHttps && certFile != null && certFile.isFile) {
            getPinnedHttpsClient(certFile)
        } else {
            httpClient
        }
        val req = Request.Builder()
            .url("$scheme://127.0.0.1:$port/health")
            .get()
            .build()
        client.newCall(req).execute().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException("HTTP ${resp.code}")
            }
            json.decodeFromString(ServerHealth.serializer(), body)
        }
    }

    private fun getPinnedHttpsClient(certFile: File): OkHttpClient {
        val stamp = "${certFile.absolutePath}:${certFile.lastModified()}:${certFile.length()}"
        cachedHttpsClient?.let { existing ->
            if (cachedHttpsKey == stamp) return existing
        }
        return synchronized(this) {
            cachedHttpsClient?.let { existing ->
                if (cachedHttpsKey == stamp) return@synchronized existing
            }
            val built = runCatching {
                val cf = CertificateFactory.getInstance("X.509")
                val ks = KeyStore.getInstance(KeyStore.getDefaultType()).apply { load(null, null) }
                FileInputStream(certFile).use { fis ->
                    val certs = cf.generateCertificates(fis)
                    certs.forEachIndexed { idx, cert ->
                        ks.setCertificateEntry("atlas_$idx", cert)
                    }
                }
                val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
                tmf.init(ks)
                val trustManager = tmf.trustManagers.filterIsInstance<X509TrustManager>().first()
                val sslCtx = SSLContext.getInstance("TLS").apply {
                    init(null, arrayOf(trustManager), null)
                }
                httpClient.newBuilder()
                    .sslSocketFactory(sslCtx.socketFactory, trustManager)
                    // Custom user certs might lack 127.0.0.1 in SAN; the request is strictly loopback
                    // and the server cert itself is pinned to our local file above.
                    .hostnameVerifier { host, _ -> host == "127.0.0.1" || host == "localhost" }
                    .build()
            }.getOrDefault(httpClient)
            cachedHttpsKey = stamp
            cachedHttpsClient = built
            built
        }
    }
}
