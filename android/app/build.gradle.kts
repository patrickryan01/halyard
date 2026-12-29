plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

fun prop(name: String, default: String) = (project.findProperty(name) as String?) ?: default

android {
    namespace = "ai.embernet.halyard"
    compileSdk = 36
    // The NDK the release workflow installs. AGP looks for exactly this folder to strip the native libraries and extract their symbols; with a different one it
    // packs them as they are and the bundle carries no symbols (Play: "you've not uploaded debug symbols").
    ndkVersion = "27.2.12479018"

    defaultConfig {
        applicationId = "ai.embernet.halyard"
        minSdk = 28
        targetSdk = 36
        versionCode = prop("halyardVersionCode", "10006").toInt()
        versionName = prop("halyardVersionName", "1.0.6")
        ndk { abiFilters += prop("halyardAbi", "arm64-v8a,armeabi-v7a,x86_64").split(",") }
    }

    sourceSets.getByName("main").kotlin.srcDir("../ember-ui/native")

    signingConfigs {
        create("release") {
            val ks = System.getenv("HALYARD_ANDROID_KEYSTORE")
            if (ks != null) {
                storeFile = file(ks)
                storePassword = System.getenv("HALYARD_ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("HALYARD_ANDROID_KEY_ALIAS") ?: "halyard-upload"
                keyPassword = System.getenv("HALYARD_ANDROID_KEYSTORE_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            ndk { debugSymbolLevel = "FULL" }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (System.getenv("HALYARD_ANDROID_KEYSTORE") != null) signingConfig = signingConfigs.getByName("release")
        }
    }
    buildFeatures { compose = true; buildConfig = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    packaging { jniLibs { useLegacyPackaging = false } }
    testOptions { unitTests.isReturnDefaultValues = true }
    lint {
        abortOnError = true
        disable += setOf("MissingTranslation", "ExtraTranslation", "GradleDependency", "NewerVersionAvailable", "IconLauncherShape", "SetTextI18n")
    }
    // the desktop's own word lists are the phone's: one catalog, 13 languages
    sourceSets["main"].assets.srcDir(layout.buildDirectory.dir("generated/i18n"))
}

val copyI18n by tasks.registering(Copy::class) {
    from(rootProject.file("../ui/web/i18n")) { include("*.json"); exclude("keys.json"); into("i18n") }
    into(layout.buildDirectory.dir("generated/i18n"))
}
tasks.matching { it.name.contains("Lint", true) || (it.name.startsWith("merge") && it.name.endsWith("Assets")) }.configureEach { dependsOn(copyI18n) }

dependencies {
    implementation(files("../core/halyardcore.aar"))
    val bom = platform("androidx.compose:compose-bom:2025.02.00")
    implementation(bom)
    implementation("androidx.activity:activity-compose:1.10.0")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.browser:browser:1.8.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.window:window:1.3.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation(project(":pdftools"))
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
