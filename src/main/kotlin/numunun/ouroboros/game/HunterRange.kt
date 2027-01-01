package numunun.ouroboros.game

import numunun.ouroboros.config.Keys
import numunun.ouroboros.config.SettingValues
import numunun.ouroboros.core.AlarmZone
import numunun.ouroboros.core.ChainColor
import numunun.ouroboros.core.GameSession
import org.bukkit.Bukkit
import org.bukkit.GameMode
import org.bukkit.entity.Player

/** 경보가 울리는 거리. 나갈 때 몸이 남는 거리이기도 하다. */
val SettingValues.alertRange: Double
    get() = maxOf(this[Keys.ALARM_BOX_RANGE], this[Keys.ALARM_SOUND_RANGE])

/** [owner] 에게 가장 가까운 헌터까지의 축별 최대 거리. 같은 월드에서 실제로 사냥할 수 있는 사람만 센다. */
fun nearestHunter(session: GameSession, color: ChainColor, owner: Player, holds: RespawnHoldService): Double? {
    val hunterColor = session.hunterOf(color) ?: return null
    val here = owner.location
    return session.team(hunterColor)?.members.orEmpty()
        .mapNotNull { Bukkit.getPlayer(it) }
        .filter {
            it.world == owner.world && !it.isDead &&
                    it.gameMode != GameMode.SPECTATOR && !holds.isHeld(it.uniqueId)
        }
        .minOfOrNull {
            val there = it.location
            AlarmZone.boxDistance(there.x - here.x, there.y - here.y, there.z - here.z)
        }
}
