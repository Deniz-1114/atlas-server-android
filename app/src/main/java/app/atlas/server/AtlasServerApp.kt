package app.atlas.server

import android.app.Application
import app.atlas.server.data.HealthClient
import app.atlas.server.data.ServerSettingsStore

class AtlasServerApp : Application() {

    lateinit var settings: ServerSettingsStore
        private set

    lateinit var healthClient: HealthClient
        private set

    override fun onCreate() {
        super.onCreate()
        instance = this
        settings = ServerSettingsStore(this)
        healthClient = HealthClient()
    }

    companion object {
        lateinit var instance: AtlasServerApp
            private set
    }
}
