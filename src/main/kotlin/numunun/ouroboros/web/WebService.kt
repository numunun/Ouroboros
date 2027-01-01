package numunun.ouroboros.web

import numunun.ouroboros.config.Keys
import numunun.ouroboros.config.SettingValues
import org.bukkit.plugin.Plugin
import java.io.IOException
import java.nio.file.Files

/**
 * 설정에 맞춰 [WebServer] 를 켜고 끈다.
 *
 * 게임을 일부러 넘겨받지 않는다. 남은 색이 밖에서 보이면 누가 누구를 잡았는지
 * 짐작할 수 있으므로, 웹으로는 게임 현황을 하나도 내보내지 않는다.
 */
class WebService(
    private val plugin: Plugin,
    private val settings: SettingValues,
) : AutoCloseable {

    private var server: WebServer? = null
    private var openedPort: Int? = null

    init {
        settings.onChange { if (it == Keys.WEB_ENABLED || it == Keys.WEB_PORT) apply() }
    }

    /** 지금 설정대로 맞춘다. 바뀐 게 없으면 그대로 둔다. */
    fun apply() {
        val wanted = if (settings[Keys.WEB_ENABLED]) settings[Keys.WEB_PORT] else null
        if (wanted == openedPort) return
        close()
        if (wanted == null) return

        val root = plugin.dataFolder.toPath().resolve("web")
        try {
            Files.createDirectories(root)
            server = WebServer(root, wanted)
        } catch (e: IOException) {
            plugin.logger.severe("웹사이트를 열지 못했습니다 (포트 $wanted): ${e.message}")
            return
        }
        openedPort = wanted
        plugin.logger.info("웹사이트를 열었습니다: http://<서버 주소>:$wanted/ (파일: $root)")
    }

    override fun close() {
        server?.close()
        server = null
        openedPort = null
    }
}
