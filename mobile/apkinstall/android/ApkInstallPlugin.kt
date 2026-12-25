package dev.mygo

import android.content.Intent
import androidx.core.content.FileProvider
import org.json.JSONObject
import java.io.File

/** Hands a package the app downloaded to the system's installer. */
class ApkInstallPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method != "open") {
            reply.failure(PluginFailure("NoMethod", method))
            return
        }
        val activity = PluginHost.activity
        if (activity == null) {
            reply.failure(PluginFailure("Failed", "the app is not showing"))
            return
        }
        try {
            // The host's provider, for the files of the app (Shell.OpenPath).
            val uri = FileProvider.getUriForFile(activity, activity.packageName + ".mygo.files", File(args.getString("path")))
            activity.startActivity(Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
            reply.success(null)
        } catch (e: Exception) {
            reply.failure(PluginFailure("Failed", e.message ?: e.toString()))
        }
    }
}
