package ai.embernet.halyard

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager

class App : Application() {
    override fun onCreate() {
        super.onCreate()
        instance = this
        I18n.load(this)
        initPdfTools()
        val nm = getSystemService(NotificationManager::class.java)
        NotifySound.apply(this)
        nm.createNotificationChannel(NotificationChannel("sync", t("Mail connection"), NotificationManager.IMPORTANCE_MIN))
    }

    companion object { lateinit var instance: App }
}
