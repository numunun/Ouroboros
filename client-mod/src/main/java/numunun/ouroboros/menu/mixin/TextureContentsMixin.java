package numunun.ouroboros.menu.mixin;

import com.mojang.blaze3d.platform.NativeImage;
import net.minecraft.client.renderer.texture.MipmapStrategy;
import net.minecraft.client.renderer.texture.TextureContents;
import net.minecraft.client.resources.metadata.texture.TextureMetadataSection;
import net.minecraft.resources.Identifier;
import net.minecraft.server.packs.resources.ResourceProvider;
import numunun.ouroboros.menu.MenuScreen;
import org.spongepowered.asm.mixin.Mixin;
import org.spongepowered.asm.mixin.injection.At;
import org.spongepowered.asm.mixin.injection.Inject;
import org.spongepowered.asm.mixin.injection.callback.CallbackInfoReturnable;

import java.io.FileNotFoundException;
import java.io.IOException;

/**
 * 모드 안의 그림은 Fabric API 가 있어야 게임이 읽는다. 그림 세 장 때문에 그 모드를 더 받게 하지 않으려고,
 * 우리 이름으로 된 그림만 jar 에서 직접 읽어 준다.
 */
@Mixin(TextureContents.class)
abstract class TextureContentsMixin {
    @Inject(method = "load", at = @At("HEAD"), cancellable = true)
    private static void ouroboros$loadFromJar(ResourceProvider resources, Identifier id, CallbackInfoReturnable<TextureContents> result) throws IOException {
        if (!id.getNamespace().equals("ouroboros_menu")) return;
        try (var in = MenuScreen.class.getResourceAsStream("/assets/ouroboros_menu/" + id.getPath())) {
            if (in == null) throw new FileNotFoundException(id.toString());
            // 줄여 그려도 부드럽게(blur), 가장자리가 반대편과 섞이지 않게(clamp)
            var smooth = new TextureMetadataSection(true, true, MipmapStrategy.AUTO, TextureMetadataSection.DEFAULT_ALPHA_CUTOFF_BIAS);
            result.setReturnValue(new TextureContents(NativeImage.read(in), smooth));
        }
    }
}
