package numunun.ouroboros.preview;

import com.mojang.blaze3d.platform.InputConstants;
import net.fabricmc.api.ClientModInitializer;
import net.minecraft.client.Minecraft;
import net.minecraft.client.Screenshot;
import net.minecraft.client.gui.screens.ConnectScreen;
import net.minecraft.client.gui.screens.Screen;
import net.minecraft.client.gui.screens.TitleScreen;
import net.minecraft.client.gui.screens.multiplayer.JoinMultiplayerScreen;
import net.minecraft.client.gui.screens.options.OptionsScreen;
import net.minecraft.client.input.KeyEvent;
import numunun.ouroboros.menu.MenuScreen;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.concurrent.CompletableFuture;
import java.util.function.Supplier;

/**
 * 개발용: 시작 화면을 여러 창 크기로 찍고, 화면이 제대로 바뀌는지 확인한 뒤 끈다. 배포 파일에는 들어가지 않는다.
 * ./gradlew -p client-mod runPreview  →  client-mod/run/screenshots
 */
public final class Preview implements ClientModInitializer {
    private static final Path CONFIG = Path.of("config/ouroboros-menu.json"); // 실행 폴더는 client-mod/run
    private static final int[][] SIZES = {{1280, 720}, {854, 480}, {1500, 860}, {700, 900}};

    @Override
    public void onInitializeClient() {
        Thread thread = new Thread(this::run, "ouroboros-preview");
        thread.setDaemon(true);
        thread.start();
    }

    private void run() {
        try {
            Minecraft mc;
            do Thread.sleep(300);
            while ((mc = Minecraft.getInstance()) == null || mc.gui == null || mc.gui.screen() == null || mc.gui.overlay() != null);
            Minecraft game = mc;
            Thread.sleep(1000);
            check("첫 화면", on(game, () -> game.gui.screen() instanceof MenuScreen));
            // 주소를 알 때만 서버 목록 대신 시작 화면으로 돌아온다
            boolean address = Files.exists(CONFIG) && !Files.readString(CONFIG).contains("\"address\": \"\"");
            check("서버에서 나온 뒤", on(game, () -> {
                game.gui.setScreen(new JoinMultiplayerScreen(new TitleScreen()));
                return game.gui.screen() instanceof MenuScreen == address;
            }));
            check("설정 화면은 그대로", on(game, () -> {
                game.gui.setScreen(new OptionsScreen(new MenuScreen(), game.options));
                return game.gui.screen() instanceof OptionsScreen;
            }));
            check("빈 화면 대신", on(game, () -> {
                game.gui.setScreen((Screen) null);
                return game.gui.screen() instanceof MenuScreen;
            }));
            // 밖으로 접속하지 않도록 주소가 없거나 이 컴퓨터일 때만 눌러 본다
            String config = Files.exists(CONFIG) ? Files.readString(CONFIG) : "";
            if (!address || config.contains("\"127.0.0.1")) {
                check("Return 으로 시작", on(game, () -> {
                    game.gui.screen().keyPressed(new KeyEvent(InputConstants.KEY_RETURN, 0, 0, false));
                    return address ? game.gui.screen() instanceof ConnectScreen : game.gui.screen() instanceof JoinMultiplayerScreen;
                }));
                Thread.sleep(1500);
                on(game, () -> {
                    game.gui.setScreen(new TitleScreen());
                    return null;
                });
            }
            for (int[] size : SIZES) {
                on(game, () -> {
                    game.getWindow().setWindowed(size[0], size[1]);
                    return null;
                });
                Thread.sleep(1200);
                shoot(game);
            }
        } catch (Throwable e) {
            System.out.println("PREVIEW 오류 " + e);
        }
        Minecraft.getInstance().execute(Minecraft.getInstance()::stop);
    }

    private static void shoot(Minecraft game) throws Exception {
        on(game, () -> {
            System.out.println("PREVIEW 찍음 " + game.getWindow().getWidth() + "x" + game.getWindow().getHeight() + " 배율 " + game.getWindow().getGuiScale());
            Screenshot.grab(game, false);
            return null;
        });
        Thread.sleep(1200);
    }

    private static <T> T on(Minecraft game, Supplier<T> action) throws Exception {
        return CompletableFuture.supplyAsync(action, game).get();
    }

    private static void check(String name, boolean ok) {
        System.out.println("PREVIEW " + (ok ? "통과 " : "실패 ") + name);
    }
}
