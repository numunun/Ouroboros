package numunun.ouroboros.menu.mixin;

import net.minecraft.client.Minecraft;
import net.minecraft.client.gui.Gui;
import net.minecraft.client.gui.screens.Screen;
import numunun.ouroboros.menu.MenuScreen;
import org.spongepowered.asm.mixin.Final;
import org.spongepowered.asm.mixin.Mixin;
import org.spongepowered.asm.mixin.Shadow;
import org.spongepowered.asm.mixin.injection.At;
import org.spongepowered.asm.mixin.injection.ModifyVariable;

/** 화면이 바뀔 때마다 지나는 한 곳. 기본 시작 화면이 열리려 하면 우리 화면으로 바꾼다. */
@Mixin(Gui.class)
abstract class GuiMixin {
    @Shadow
    @Final
    private Minecraft minecraft;

    @ModifyVariable(method = "setScreen", at = @At("HEAD"), argsOnly = true)
    private Screen ouroboros$replaceTitle(Screen screen) {
        return MenuScreen.replace(minecraft, screen);
    }
}
