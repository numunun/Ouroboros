package numunun.ouroboros.menu;

import com.mojang.blaze3d.platform.cursor.CursorTypes;
import net.minecraft.client.gui.GuiGraphicsExtractor;
import net.minecraft.client.gui.components.Button;
import net.minecraft.network.chat.Component;

/** 둥근 단추. 그림은 픽셀 단위로 그리고, 누르는 자리만 GUI 단위로 바꿔 부모에 맡긴다. */
final class PillButton extends Button {
    private final int px, py, pw, ph, guiScale;
    private final float textSize;
    private final boolean main;

    PillButton(int px, int py, int pw, int ph, int guiScale, float textSize, String label, boolean main, OnPress press) {
        super(Math.floorDiv(px, guiScale), Math.floorDiv(py, guiScale), Math.ceilDiv(pw, guiScale), Math.ceilDiv(ph, guiScale),
                Component.literal(label), press, DEFAULT_NARRATION);
        this.px = px;
        this.py = py;
        this.pw = pw;
        this.ph = ph;
        this.guiScale = guiScale;
        this.textSize = textSize;
        this.main = main;
    }

    @Override
    protected void extractContents(GuiGraphicsExtractor g) {
        boolean hot = isHovered() || isFocused();
        if (isHovered()) g.requestCursor(CursorTypes.POINTING_HAND);

        var pose = g.pose();
        pose.pushMatrix();
        pose.scale(1f / guiScale, 1f / guiScale);
        if (isFocused()) {  // 키보드로 고를 때 보이는 테두리
            int o = Math.max(3, ph / 14), i = Math.max(2, o / 2);
            Art.pill(g, px - o - i, py - o - i, pw + 2 * (o + i), ph + 2 * (o + i), MenuScreen.INK);
            Art.pill(g, px - o, py - o, pw + 2 * o, ph + 2 * o, MenuScreen.GROUND);
        }
        Art.pill(g, px, py, pw, ph, main ? (hot ? 0xFFFF983A : MenuScreen.ACCENT) : (hot ? 0xFF33333A : 0xFF26262B));
        String label = getMessage().getString();
        float width = Art.width("black", label, textSize, -0.02f);
        Art.text(g, "black", label, px + (pw - width) / 2f, py + ph / 2f + textSize * 0.36f, textSize, -0.02f,
                main ? 0xFF000000 : MenuScreen.INK);
        pose.popMatrix();
    }
}
