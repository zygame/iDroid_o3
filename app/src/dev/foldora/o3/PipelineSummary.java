// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

// Export-time only. Keep attachment formats, never module addresses.
final class PipelineSummary {
    private static final Pattern COLORS = Pattern.compile("colors (\\[[0-9, ]{1,100}\\])");
    static String read(File file, long limit) {
        int signals = 0, failed = 0, format542 = 0, widget = 0;
        Map<String, Integer> formats = new LinkedHashMap<>();
        try (FileInputStream stream = new FileInputStream(file)) {
            stream.getChannel().position(Math.max(0, stream.getChannel().size() - limit));
            BufferedReader reader = new BufferedReader(new InputStreamReader(stream, "UTF-8"));
            String line;
            while ((line = reader.readLine()) != null) {
                if (line.contains("driver ended vkCreateGraphicsPipelines with signal 11:")) signals++;
                if (line.contains("attachment format 542)") && line.contains("rt-refused-translation"))
                    format542++;
                if (line.contains("pipeline refused: client ") && line.contains("WidgetRenderer_")) widget++;
                if (!line.contains("metal2vulkan: pipeline not made:")) continue;
                failed++;
                Matcher m = COLORS.matcher(line);
                if (m.find()) {
                    String key = m.group(1);
                    if (formats.size() < 8 || formats.containsKey(key))
                        formats.put(key, formats.getOrDefault(key, 0) + 1);
                }
            }
        } catch (IOException ignored) {
            return "unavailable";
        }
        return "graphics_sig11=" + signals + " pipeline_not_made=" + failed + " colors=" + formats
                + " format542_lines=" + format542 + " widget_refusals=" + widget;
    }
}
