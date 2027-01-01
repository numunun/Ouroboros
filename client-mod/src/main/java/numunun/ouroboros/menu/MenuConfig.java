package numunun.ouroboros.menu;

import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import net.fabricmc.loader.api.FabricLoader;
import net.minecraft.client.multiplayer.resolver.ServerAddress;

import java.nio.file.Files;
import java.nio.file.Path;

/** 런처가 적어 주는 서버 주소 (config/ouroboros-menu.json). 없거나 잘못됐으면 빈 주소. */
record MenuConfig(String address) {

    static MenuConfig load() {
        Path file = FabricLoader.getInstance().getConfigDir().resolve("ouroboros-menu.json");
        try {
            JsonObject json = JsonParser.parseString(Files.readString(file)).getAsJsonObject();
            String address = json.get("address").getAsString().trim();
            if (!address.isEmpty() && ServerAddress.isValidAddress(address)) return new MenuConfig(address);
        } catch (Exception ignored) {
            // 런처 없이 모드만 넣은 경우. 서버 목록 버튼으로 대신한다.
        }
        return new MenuConfig("");
    }

    boolean hasAddress() {
        return !address.isEmpty();
    }
}
