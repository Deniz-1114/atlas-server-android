plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
}

val atlasVersionCode: Int = (
    (project.findProperty("ATLAS_VERSION_CODE") as String?)
        ?: System.getenv("ATLAS_VERSION_CODE")
    )?.trim()?.toIntOrNull()?.takeIf { it > 0 } ?: 10100

val atlasVersionName: String = (
    (project.findProperty("ATLAS_VERSION_NAME") as String?)
        ?: System.getenv("ATLAS_VERSION_NAME")
    )?.trim()?.removePrefix("v")?.takeIf { it.isNotEmpty() } ?: "1.1.0"

val releaseKeystorePath: String? = (
    (project.findProperty("ATLAS_KEYSTORE_PATH") as String?)
        ?: System.getenv("ATLAS_KEYSTORE_PATH")
    )?.trim()?.takeIf { it.isNotEmpty() }
val releaseKeystorePassword: String? = (
    (project.findProperty("ATLAS_KEYSTORE_PASSWORD") as String?)
        ?: System.getenv("ATLAS_KEYSTORE_PASSWORD")
    )?.takeIf { it.isNotEmpty() }
val releaseKeyAlias: String? = (
    (project.findProperty("ATLAS_KEY_ALIAS") as String?)
        ?: System.getenv("ATLAS_KEY_ALIAS")
    )?.trim()?.takeIf { it.isNotEmpty() }
val releaseKeyPassword: String? = (
    (project.findProperty("ATLAS_KEY_PASSWORD") as String?)
        ?: System.getenv("ATLAS_KEY_PASSWORD")
    )?.takeIf { it.isNotEmpty() }

val hasReleaseSigning: Boolean = releaseKeystorePath != null &&
    file(releaseKeystorePath).isFile &&
    releaseKeystorePassword != null &&
    releaseKeyAlias != null &&
    releaseKeyPassword != null

android {
    namespace = "app.atlas.server"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.atlas.server"
        minSdk = 24
        targetSdk = 35
        versionCode = atlasVersionCode
        versionName = atlasVersionName
    }

    splits {
        abi {
            isEnable = true
            reset()
            include("arm64-v8a", "armeabi-v7a")
            isUniversalApk = true
        }
    }

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(releaseKeystorePath!!)
                storePassword = releaseKeystorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
        release {
            isMinifyEnabled = false
            isShrinkResources = false
            // Use real release keystore when provided via Gradle properties or CI secrets;
            // otherwise fall back to debug key so sideloaded CI APKs remain directly installable.
            signingConfig = if (hasReleaseSigning) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

val abiVersionOffsets = mapOf(
    "armeabi-v7a" to 1,
    "arm64-v8a" to 2
)

androidComponents {
    onVariants { variant ->
        variant.outputs.forEach { output ->
            val abiFilter = output.filters.find {
                it.filterType == com.android.build.api.variant.FilterConfiguration.FilterType.ABI
            }
            val offset = abiFilter?.identifier?.let { abiVersionOffsets[it] } ?: 0
            output.versionCode.set(atlasVersionCode * 10 + offset)
        }
    }
}

dependencies {
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar", "*.jar"))))

    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")
    implementation("androidx.activity:activity-compose:1.9.3")

    // Compose BOM (Material 3 UI)
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")

    // Lightweight local /health polling & JSON decoding
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.7.3")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")

    // Persistent server settings
    implementation("androidx.datastore:datastore-preferences:1.1.1")

    // Pure-Java QR code matrix encoder for endpoint sharing (TV box -> phone)
    implementation("com.google.zxing:core:3.5.3")

    testImplementation("junit:junit:4.13.2")
}
