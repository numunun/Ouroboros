package numunun.ouroboros.menu;

import com.google.gson.JsonArray;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import net.minecraft.client.gui.GuiGraphicsExtractor;
import net.minecraft.client.gui.GuiPipeline;
import net.minecraft.resources.Identifier;

import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Objects;

/**
 * 글자판 그림으로 글씨와 둥근 단추를 그린다. 좌표와 크기는 모두 화면 픽셀 기준이다
 * (부르는 쪽이 GUI 배율을 미리 풀어 둔다).
 */
final class Art {
    private static final Identifier ATLAS = id("textures/gui/atlas.png");
    private static final Identifier RING_LARGE = id("textures/gui/ring_1024.png");
    private static final Identifier RING_SMALL = id("textures/gui/ring_512.png");
    private static final JsonObject META = meta();
    private static final int SIZE = META.get("size").getAsInt();

    private Art() {
    }

    private static Identifier id(String path) {
        return Identifier.fromNamespaceAndPath("ouroboros_menu", path);
    }

    private static JsonObject meta() {
        var in = Objects.requireNonNull(Art.class.getResourceAsStream("/assets/ouroboros_menu/atlas.json"), "atlas.json");
        try (var reader = new InputStreamReader(in, StandardCharsets.UTF_8)) {
            return JsonParser.parseReader(reader).getAsJsonObject();
        } catch (java.io.IOException e) {
            throw new java.io.UncheckedIOException(e);
        }
    }

    /** 그릴 크기보다 크면서 가장 작은 판. 두 배 넘게 줄이면 글자가 거칠어진다. */
    private static JsonObject level(String font, float px, String text) {
        JsonObject best = null;
        for (var e : META.getAsJsonObject("fonts").getAsJsonArray(font)) {
            JsonObject level = e.getAsJsonObject();
            JsonObject glyphs = level.getAsJsonObject("glyphs");
            if (!text.chars().allMatch(c -> glyphs.has(String.valueOf((char) c)))) continue;
            // 큰 것부터 적혀 있으므로, 아직 충분히 크면 더 작은 것으로 바꾼다
            if (best == null || level.get("px").getAsInt() >= px) best = level;
        }
        return best;
    }

    static boolean canDraw(String text) {
        return level("bold", 22, text) != null;
    }

    static float width(String font, String text, float px, float spacing) {
        JsonObject level = level(font, px, text);
        float scale = px / level.get("px").getAsInt(), sum = 0;
        for (int i = 0; i < text.length(); i++) sum += glyph(level, text.charAt(i)).get(4).getAsFloat() * scale + spacing * px;
        return sum - spacing * px;
    }

    /** baseline 은 글자 아랫선의 y. spacing 은 글자 크기에 대한 자간 비율. */
    static void text(GuiGraphicsExtractor g, String font, String text, float x, float baseline, float px, float spacing, int color) {
        JsonObject level = level(font, px, text);
        float scale = px / level.get("px").getAsInt();
        int height = level.get("h").getAsInt(), up = level.get("up").getAsInt();
        for (int i = 0; i < text.length(); i++) {
            JsonArray glyph = glyph(level, text.charAt(i));
            int w = glyph.get(2).getAsInt();
            if (w > 0) {
                sprite(g, ATLAS, x - glyph.get(3).getAsInt() * scale, Math.round(baseline) - up * scale, scale,
                        glyph.get(0).getAsInt(), glyph.get(1).getAsInt(), w, height, SIZE, color);
            }
            x += glyph.get(4).getAsFloat() * scale + spacing * px;
        }
    }

    private static JsonArray glyph(JsonObject level, char c) {
        return level.getAsJsonObject("glyphs").getAsJsonArray(String.valueOf(c));
    }

    /** 양 끝이 둥근 단추 바탕. 홀수 높이면 반원과 가운데 사이에 틈이 보여서 짝수로 맞춘다. */
    static void pill(GuiGraphicsExtractor g, int x, int y, int w, int h, int color) {
        h += h % 2;
        JsonArray disc = null;
        for (var e : META.getAsJsonArray("discs")) {
            if (disc == null || e.getAsJsonArray().get(2).getAsInt() >= h) disc = e.getAsJsonArray();
        }
        int d = disc.get(2).getAsInt(), u = disc.get(0).getAsInt(), v = disc.get(1).getAsInt(), r = h / 2;
        float scale = (float) h / d;
        sprite(g, ATLAS, x, y, scale, u, v, d / 2, d, SIZE, color);
        sprite(g, ATLAS, x + w - r, y, scale, u + d / 2, v, d / 2, d, SIZE, color);
        g.fill(x + r, y, x + w - r, y + h, color);
    }

    static void ring(GuiGraphicsExtractor g, float x, float y, float size) {
        int src = size > 560 ? 1024 : 512;
        sprite(g, src == 1024 ? RING_LARGE : RING_SMALL, x, y, size / src, 0, 0, src, src, src, 0xFFFFFFFF);
    }

    private static void sprite(GuiGraphicsExtractor g, Identifier texture, float x, float y, float scale,
                               int u, int v, int w, int h, int textureSize, int color) {
        var pose = g.pose();
        pose.pushMatrix();
        pose.translate(x, y);
        pose.scale(scale, scale);
        g.blit(GuiPipeline.TEXTURED, texture, 0, 0, u, v, w, h, w, h, textureSize, textureSize, color);
        pose.popMatrix();
    }
}
