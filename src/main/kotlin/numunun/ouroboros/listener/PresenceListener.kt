package numunun.ouroboros.listener

import net.kyori.adventure.text.Component
import numunun.ouroboros.config.Keys
import numunun.ouroboros.config.SettingValues
import numunun.ouroboros.core.CombatLog
import numunun.ouroboros.core.DeathVerdict
import numunun.ouroboros.core.Role
import numunun.ouroboros.game.GameService
import numunun.ouroboros.game.LogoutBodyService
import numunun.ouroboros.game.RespawnHoldService
import numunun.ouroboros.game.RoleService
import numunun.ouroboros.ui.Messages
import org.bukkit.Bukkit
import org.bukkit.entity.Player
import org.bukkit.event.EventHandler
import org.bukkit.event.Listener
import org.bukkit.event.player.PlayerJoinEvent
import org.bukkit.event.player.PlayerQuitEvent
import org.bukkit.plugin.Plugin
import java.util.UUID

/**
 * 게임 도중 접속과 퇴장.
 *
 * - 참가자: 역할을 다시 입히고, 재접속 유예를 걸고, 휴면 상태를 갱신한다.
 * - 시작 때 없던 사람: 관전자
 * - 헌터가 가까이 있을 때 나간 주인: 몸이 잠시 남는다. [LogoutBodyService]
 * - 헌터에게 맞은 직후 나간 주인: 잡힌 것으로 처리한다. 나갔다 들어오는 것으로 사냥을 피하지 못하게.
 */
class PresenceListener(
    private val plugin: Plugin,
    private val game: GameService,
    private val roles: RoleService,
    private val holds: RespawnHoldService,
    private val bodies: LogoutBodyService,
    private val combat: CombatLog,
    private val settings: SettingValues,
) : Listener {

    /** 나가면서 잡힌 사람. 다시 들어왔을 때 까닭을 알려 준다. */
    private val caughtLeaving = HashMap<UUID, Component>()

    init {
        bodies.onCaught = { caughtLeaving[it] = Messages.BODY_CAUGHT }
    }

    @EventHandler
    fun onJoin(event: PlayerJoinEvent) {
        val player = event.player
        val session = game.session
        val caught = caughtLeaving.remove(player.uniqueId)

        // 게임이 끝날 때 오프라인이었던 사람. 남은 능력치를 되돌린다.
        if (session == null) {
            if (roles.isMarked(player)) roles.reset(player)
            return
        }

        val id = player.uniqueId
        if (!session.isMember(id)) {
            session.addSpectator(id)
            roles.apply(player, Role.SPECTATOR)
            player.sendMessage(Messages.JOINED_MID_GAME)
            return
        }

        roles.apply(player, session.roleOf(id))
        val resumed = bodies.reclaim(player)
        game.refreshPresence(quiet = setOf(id))
        if (!resumed) holds.onRejoin(player)

        caught?.let { player.sendMessage(it) }
        val color = session.colorOf(id) ?: return
        player.sendMessage(Messages.yourColor(color))
        player.sendMessage(Messages.currentTarget(session.targetOf(color)))
    }

    @EventHandler
    fun onQuit(event: PlayerQuitEvent) {
        // 운영자가 내보낸 것은 도망이 아니다.
        if (event.reason != PlayerQuitEvent.QuitReason.KICKED) {
            captureIfFleeing(event.player)
            bodies.leave(event.player) // 위에서 잡혔으면 이미 주인이 아니라서 남지 않는다
        }
        game.refreshPresence(leaving = event.player.uniqueId)
    }

    /** 휴면으로 바뀌면 사슬에서 빠져 판정할 수 없으므로 접속 상태를 갱신하기 전에 부른다. */
    private fun captureIfFleeing(player: Player) {
        val session = game.session ?: return
        val id = player.uniqueId
        val windowMillis = settings[Keys.LOGOUT_CAPTURE_SECONDS] * 1000L
        val hunter = combat.killerOf(id, direct = null, System.currentTimeMillis(), windowMillis) ?: return
        if (session.judgeDeath(id, hunter) != DeathVerdict.CAPTURE) return

        val hunterColor = session.colorOf(hunter) ?: return
        val preyColor = session.colorOf(id) ?: return
        plugin.logger.info(
            "[quit] ${player.name}(${preyColor.name}) ← ${Bukkit.getOfflinePlayer(hunter).name}(${hunterColor.name})" +
                    " 맞은 직후 퇴장 : CAPTURE"
        )
        combat.forget(id)
        caughtLeaving[id] = Messages.CAUGHT_LEAVING
        game.capture(hunterColor, preyColor)
    }
}
