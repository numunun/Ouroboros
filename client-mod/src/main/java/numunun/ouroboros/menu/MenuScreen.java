package numunun.ouroboros.menu;

import net.minecraft.SharedConstants;
import net.minecraft.client.Minecraft;
import net.minecraft.client.gui.GuiGraphicsExtractor;
import net.minecraft.client.gui.screens.ConnectScreen;
import net.minecraft.client.gui.screens.Screen;
import net.minecraft.client.gui.screens.TitleScreen;
import net.minecraft.client.gui.screens.multiplayer.JoinMultiplayerScreen;
import net.minecraft.client.gui.screens.options.OptionsScreen;
import net.minecraft.client.input.KeyEvent;
import net.minecraft.client.multiplayer.ServerData;
import net.minecraft.client.multiplayer.resolver.ServerAddress;
import net.minecraft.network.chat.Component;
import net.minecraft.sounds.Music;
import net.minecraft.sounds.Musics;

/**
 * 시작 화면. 왼쪽에 이름과 단추, 오른쪽에 색 고리, 아래에 서버 주소.
 *
 * 고리는 늘 같은 그림이다. 게임 현황(남은 색, 접속자 등)은 일부러 보여 주지도, 묻지도 않는다.
 * 밖에서 보이면 누가 누구를 잡았는지 짐작할 수 있다.
 */
public final class MenuScreen extends Screen {
    static final int GROUND = 0xFF000000, INK = 0xFFF4F3EF, MUTED = 0xFF85858E, LINE = 0xFF1D1D21;
    /** 누를 수 있는 것에만 쓴다 */
    static final int ACCENT = 0xFFFF8413;

    private static final String NAME = "OUROBOROS", TAGLINE = "마인크래프트 원형 꼬리잡기";
    private static final String NOTICE = "Copyright Mojang AB. Do not distribute!";

    private static final int HEIGHT = 54, MIN_TEXT = 11;

    private final MenuConfig config = MenuConfig.load();

    /** 화면 픽셀 기준. unit 은 1280x720 에서 1 이다. */
    private int guiScale, pixelWidth, pixelHeight, left;
    private float unit;
    /** 화면 1포인트가 몇 픽셀인지 (레티나는 2). 창이 작아도 글자가 MIN_TEXT 포인트보다 작아지지 않게 한다. */
    private float point;
    private PillButton main;

    public MenuScreen() {
        super(Component.literal("Ouroboros"));
    }

    /** 기본 시작 화면과, 주소를 아는 경우의 서버 목록(서버에서 나오면 열린다)을 이 화면으로 바꾼다. */
    public static Screen replace(Minecraft minecraft, Screen next) {
        boolean title = next == null ? minecraft.level == null : next.getClass() == TitleScreen.class;
        if (title) return new MenuScreen();
        if (next != null && next.getClass() == JoinMultiplayerScreen.class && MenuConfig.load().hasAddress()) return new MenuScreen();
        return next;
    }

    @Override
    protected void init() {
        var window = minecraft.getWindow();
        guiScale = window.getGuiScale();
        pixelWidth = window.getWidth();
        pixelHeight = window.getHeight();
        unit = Math.min(pixelWidth / 1280f, pixelHeight / 720f);
        left = Math.max(at(72), (pixelWidth - at(1480)) / 2);

        point = (float) pixelWidth / Math.max(1, window.getScreenWidth());

        // 단추는 모두 같은 높이. 가장 중요한 하나만 색으로 구분한다.
        int top = middle() + at(42), second = top + at(HEIGHT + 12);
        main = config.hasAddress()
                ? button(left, top, 220, "서버 접속", true, this::join)
                : button(left, top, 220, "서버 목록", true, () -> minecraft.gui.setScreen(new JoinMultiplayerScreen(this)));
        addRenderableWidget(main);
        addRenderableWidget(button(left, second, 104, "설정", false,
                () -> minecraft.gui.setScreen(new OptionsScreen(this, minecraft.options))));
        addRenderableWidget(button(left + at(104 + 12), second, 104, "게임 종료", false, minecraft::stop));
    }

    /** 아무 단추도 고르지 않았으면 Return 은 가장 중요한 단추를 누른다 */
    @Override
    public boolean keyPressed(KeyEvent event) {
        if (getFocused() == null && event.isConfirmation() && !event.repeat()) {
            main.onPress(event);
            return true;
        }
        return super.keyPressed(event);
    }

    private PillButton button(int x, int y, int w, String label, boolean accent, Runnable action) {
        return new PillButton(x, y, at(w), at(HEIGHT), guiScale, Math.max(MIN_TEXT * point, 18 * unit), label, accent, b -> action.run());
    }

    private int at(float value) {
        return Math.round(value * unit);
    }

    /** 아래 띠를 뺀 나머지의 가운데 */
    private int middle() {
        return (pixelHeight - at(56)) / 2;
    }

    private void join() {
        var server = new ServerData("Ouroboros", config.address(), ServerData.Type.OTHER);
        ConnectScreen.startConnecting(this, minecraft, ServerAddress.parseString(config.address()), server, false, null);
    }

    @Override
    public void extractBackground(GuiGraphicsExtractor g) {
        g.fill(0, 0, width + 1, height + 1, GROUND); // 창 크기가 배율로 나누어떨어지지 않으면 끝에 한 줄이 남는다

        var pose = g.pose();
        pose.pushMatrix();
        pose.scale(1f / guiScale, 1f / guiScale);

        // 웹사이트의 고리와 같은 움직임: 위아래 10초, 좌우 13초
        double seconds = System.nanoTime() / 1e9;
        float move = minecraft.options.panoramaSpeed().get().floatValue() * unit; // 손쉬운 사용의 파노라마 속도. 0 이면 멈춘다
        float ring = at(640);
        float x = Math.max(left + at(470), Math.min(pixelWidth - ring - at(8), left + at(700)));
        Art.ring(g, x + (float) Math.sin(seconds * Math.TAU / 13) * 7 * move,
                middle() - ring / 2 + (float) Math.sin(seconds * Math.TAU / 10) * 6 * move, ring);

        Art.text(g, "black", NAME, left - at(4), middle() - at(52), 76 * unit, -0.045f, INK);
        Art.text(g, "black", TAGLINE, left, middle() + at(2), 31 * unit, -0.035f, INK);
        footer(g);
        pose.popMatrix();
    }

    private void footer(GuiGraphicsExtractor g) {
        int line = pixelHeight - at(56);
        float baseline = line + at(34), size = Math.max(MIN_TEXT * point, 15 * unit);
        g.fill(left, line, pixelWidth - left, line + Math.max(1, at(1)), LINE);
        if (config.hasAddress()) {
            Art.text(g, "bold", "서버 주소", left, baseline, size, 0, MUTED);
            float x = left + Art.width("bold", "서버 주소", size, 0) + at(10);
            if (Art.canDraw(config.address())) Art.text(g, "bold", config.address(), x, baseline, size, 0, INK);
        }
        float small = Math.max(MIN_TEXT * point, 13 * unit);
        String right = "마인크래프트 " + SharedConstants.getCurrentVersion().name() + "   " + NOTICE;
        Art.text(g, "bold", right, pixelWidth - left - Art.width("bold", right, small, 0), baseline, small, 0, MUTED);
    }

    @Override
    public boolean shouldCloseOnEsc() {
        return false;
    }

    @Override
    public boolean isPauseScreen() {
        return false;
    }

    @Override
    public Music getBackgroundMusic() {
        return Musics.MENU;
    }
}
