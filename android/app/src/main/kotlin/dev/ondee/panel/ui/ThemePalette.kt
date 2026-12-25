package dev.ondee.panel.ui

/**
 * Immutable zero-blur optical Liquid Glass color tokens for Ondée's 6 French sky-and-rain presets.
 * Translucent card surfaces float over radial sky-light pools with 1dp diagonal specular rims,
 * brightened dark-theme legibility, and deepened >= 4.5:1 light-theme semantic accents.
 */
data class ThemePalette(
    val id: String,
    val isLight: Boolean,
    val bgTop: Int,
    val bgMid: Int,
    val bgBottom: Int,
    val orbTopLeft: Int,
    val orbBottomRight: Int,
    val surfaceTop: Int,
    val surfaceBottom: Int,
    val surfaceElevated: Int,
    val surfacePressed: Int,
    val pillTop: Int,
    val pillBottom: Int,
    val pillRim: Int,
    val border: Int,
    val borderActive: Int,
    val rimTopLeft: Int,
    val rimMid: Int,
    val rimBottomRight: Int,
    val specularTop: Int,
    val sheenTop: Int,
    val track: Int,
    val textPrimary: Int,
    val textSecondary: Int,
    val textDim: Int,
    val accentMoon: Int,
    val accentSky: Int,
    val accentRain: Int,
    val semanticCpu: Int,
    val semanticGpu: Int,
    val semanticRam: Int,
    val semanticDisk: Int,
    val semanticNetUp: Int,
    val semanticNetDown: Int,
    val badgeFill: Int,
    val badgeStroke: Int,
    val badgeText: Int,
    val levelWarn: Int,
    val levelCrit: Int,
    val statusOnline: Int,
    val scrim: Int,
    val standbyTime: Int,
    val standbySub: Int,
    val flipCardFill: Int,
    val flipCardBorder: Int,
) {
    /**
     * Adapts built-in semantic or user-customized hex accents so text, gauges, and sparklines
     * maintain >= 4.5:1 legibility on light themes (Aube / Bruine). Matches Web themes.js.
     */
    fun adaptAccent(color: Int): Int {
        if (!isLight) return color
        val rgb = color and 0x00FFFFFF
        val mapped =
            when (rgb) {
                0x34D399 -> semanticCpu
                0xA3E635 -> semanticGpu
                0xA78BFA -> semanticRam
                0x94A3B8 -> semanticDisk
                0x38BDF8 -> semanticNetUp
                0x7DD3FC -> accentMoon
                0xF59E0B -> semanticNetDown
                0xF5B041 -> levelWarn
                0xF06565 -> levelCrit
                else -> null
            }
        if (mapped != null) return mapped

        val alpha = (color ushr 24) and 0xFF
        val r = (color ushr 16) and 0xFF
        val g = (color ushr 8) and 0xFF
        val b = color and 0xFF
        val lum = (0.2126f * r + 0.7152f * g + 0.0722f * b) / 255f
        if (lum <= 0.45f) return color
        val scale = 0.42f / lum
        val nr = (r * scale).toInt().coerceIn(0, 255)
        val ng = (g * scale).toInt().coerceIn(0, 255)
        val nb = (b * scale).toInt().coerceIn(0, 255)
        return (alpha shl 24) or (nr shl 16) or (ng shl 8) or nb
    }

    companion object {
        const val ID_LUEUR = "lueur"
        const val ID_AUBE = "aube"
        const val ID_BRUINE = "bruine"
        const val ID_CREPUSCULE = "crepuscule"
        const val ID_HEURE_BLEUE = "heure_bleue"
        const val ID_SEREIN = "serein"

        val LUEUR =
            ThemePalette(
                id = ID_LUEUR,
                isLight = false,
                bgTop = 0xFF0A1120.toInt(),
                bgMid = 0xFF101C32.toInt(),
                bgBottom = 0xFF080D18.toInt(),
                orbTopLeft = 0x5238BDF8,
                orbBottomRight = 0x38818CF8,
                surfaceTop = 0xC220314E.toInt(),
                surfaceBottom = 0xCE10192A.toInt(),
                surfaceElevated = 0xB817243B.toInt(),
                surfacePressed = 0xD8293D5E.toInt(),
                pillTop = 0xCE263858.toInt(),
                pillBottom = 0xD8152136.toInt(),
                pillRim = 0x4CE0F2FE,
                border = 0x38A8CAEE,
                borderActive = 0x68BAE6FD,
                rimTopLeft = 0x72E0F2FE,
                rimMid = 0x2890B4DC,
                rimBottomRight = 0x38BAE6FD,
                specularTop = 0x48E0F2FE,
                sheenTop = 0x26E0F2FE,
                track = 0x2E90B4DC,
                textPrimary = 0xFFF2F7FF.toInt(),
                textSecondary = 0xFFBED1E8.toInt(),
                textDim = 0xFF8FA6C2.toInt(),
                accentMoon = 0xFF7DD3FC.toInt(),
                accentSky = 0xFF38BDF8.toInt(),
                accentRain = 0xFF67E8F9.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFA3E635.toInt(),
                semanticRam = 0xFFA78BFA.toInt(),
                semanticDisk = 0xFF94A3B8.toInt(),
                semanticNetUp = 0xFF38BDF8.toInt(),
                semanticNetDown = 0xFFF59E0B.toInt(),
                badgeFill = 0x2B7DD3FC,
                badgeStroke = 0x587DD3FC,
                badgeText = 0xFFE0F2FE.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFF06565.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xCC06080D.toInt(),
                standbyTime = 0xFFD0E0F2.toInt(),
                standbySub = 0xFF647794.toInt(),
                flipCardFill = 0xFF141B27.toInt(),
                flipCardBorder = 0x3CE0F2FE,
            )

        val AUBE =
            ThemePalette(
                id = ID_AUBE,
                isLight = true,
                bgTop = 0xFFDCE8F7.toInt(),
                bgMid = 0xFFEFF4FB.toInt(),
                bgBottom = 0xFFD8E4F3.toInt(),
                orbTopLeft = 0x5438BDF8,
                orbBottomRight = 0x3DFBBF24,
                surfaceTop = 0xD6FFFFFF.toInt(),
                surfaceBottom = 0xC6EDF4FC.toInt(),
                surfaceElevated = 0xB8E4EEF9.toInt(),
                surfacePressed = 0xE2D6E4F5.toInt(),
                pillTop = 0xEBFFFFFF.toInt(),
                pillBottom = 0xDBE6F0FA.toInt(),
                pillRim = 0x456482A8,
                border = 0x3D6482A8,
                borderActive = 0x7A0284C7,
                rimTopLeft = 0xF5FFFFFF.toInt(),
                rimMid = 0x3D7896BA,
                rimBottomRight = 0xB8FFFFFF.toInt(),
                specularTop = 0xEEFFFFFF.toInt(),
                sheenTop = 0x85FFFFFF.toInt(),
                track = 0x260F172A,
                textPrimary = 0xFF0E1A2B.toInt(),
                textSecondary = 0xFF3B4F6B.toInt(),
                textDim = 0xFF617590.toInt(),
                accentMoon = 0xFF0284C7.toInt(),
                accentSky = 0xFF0369A1.toInt(),
                accentRain = 0xFF0891B2.toInt(),
                semanticCpu = 0xFF047857.toInt(),
                semanticGpu = 0xFF4D7C0F.toInt(),
                semanticRam = 0xFF6D28D9.toInt(),
                semanticDisk = 0xFF475569.toInt(),
                semanticNetUp = 0xFF0369A1.toInt(),
                semanticNetDown = 0xFFB45309.toInt(),
                badgeFill = 0x220284C7,
                badgeStroke = 0x4F0284C7,
                badgeText = 0xFF0369A1.toInt(),
                levelWarn = 0xFFB45309.toInt(),
                levelCrit = 0xFFDC2626.toInt(),
                statusOnline = 0xFF047857.toInt(),
                scrim = 0x990F172A.toInt(),
                standbyTime = 0xFFDCE6F2.toInt(),
                standbySub = 0xFF68788E.toInt(),
                flipCardFill = 0xFF161D28.toInt(),
                flipCardBorder = 0x3CE0F2FE,
            )

        val BRUINE =
            ThemePalette(
                id = ID_BRUINE,
                isLight = true,
                bgTop = 0xFFCDE7F0.toInt(),
                bgMid = 0xFFE5F4F9.toInt(),
                bgBottom = 0xFFC5E1EC.toInt(),
                orbTopLeft = 0x520EA5E9,
                orbBottomRight = 0x4214B8A6,
                surfaceTop = 0xD2F7FDFF.toInt(),
                surfaceBottom = 0xC2E1F2F8.toInt(),
                surfaceElevated = 0xB8D6ECF4.toInt(),
                surfacePressed = 0xDEC5E4F0.toInt(),
                pillTop = 0xE8F7FDFF.toInt(),
                pillBottom = 0xD6DCF0F8.toInt(),
                pillRim = 0x4D0E7490,
                border = 0x3D0E7490,
                borderActive = 0x7A0E7490,
                rimTopLeft = 0xF5FFFFFF.toInt(),
                rimMid = 0x400E7490,
                rimBottomRight = 0xB8FFFFFF.toInt(),
                specularTop = 0xEEFFFFFF.toInt(),
                sheenTop = 0x88FFFFFF.toInt(),
                track = 0x290E7490,
                textPrimary = 0xFF0B2230.toInt(),
                textSecondary = 0xFF2F5368.toInt(),
                textDim = 0xFF54768A.toInt(),
                accentMoon = 0xFF0E7490.toInt(),
                accentSky = 0xFF0891B2.toInt(),
                accentRain = 0xFF0E7490.toInt(),
                semanticCpu = 0xFF047857.toInt(),
                semanticGpu = 0xFF3F6212.toInt(),
                semanticRam = 0xFF6D28D9.toInt(),
                semanticDisk = 0xFF334155.toInt(),
                semanticNetUp = 0xFF0E7490.toInt(),
                semanticNetDown = 0xFFB45309.toInt(),
                badgeFill = 0x240E7490,
                badgeStroke = 0x540E7490,
                badgeText = 0xFF0E5A70.toInt(),
                levelWarn = 0xFFB45309.toInt(),
                levelCrit = 0xFFB91C1C.toInt(),
                statusOnline = 0xFF047857.toInt(),
                scrim = 0x990D2230.toInt(),
                standbyTime = 0xFFC7E4EE.toInt(),
                standbySub = 0xFF597989.toInt(),
                flipCardFill = 0xFF111F27.toInt(),
                flipCardBorder = 0x38BAE6FD,
            )

        val CREPUSCULE =
            ThemePalette(
                id = ID_CREPUSCULE,
                isLight = false,
                bgTop = 0xFF191310.toInt(),
                bgMid = 0xFF261B15.toInt(),
                bgBottom = 0xFF140F0C.toInt(),
                orbTopLeft = 0x4DF59E0B,
                orbBottomRight = 0x38FB7185,
                surfaceTop = 0xC2382820.toInt(),
                surfaceBottom = 0xCE211813.toInt(),
                surfaceElevated = 0xB82D201A.toInt(),
                surfacePressed = 0xD847342A.toInt(),
                pillTop = 0xCE402E25.toInt(),
                pillBottom = 0xD8281D17.toInt(),
                pillRim = 0x4FFDE6B8,
                border = 0x3DF5C896,
                borderActive = 0x6CF5B971,
                rimTopLeft = 0x6EFDE6B8,
                rimMid = 0x28D2A073,
                rimBottomRight = 0x38F5B971,
                specularTop = 0x44FDE0B2,
                sheenTop = 0x24FFE6C4,
                track = 0x2ED2A073,
                textPrimary = 0xFFFAF3EB.toInt(),
                textSecondary = 0xFFD5C3B3.toInt(),
                textDim = 0xFFA39080.toInt(),
                accentMoon = 0xFFF5B971.toInt(),
                accentSky = 0xFFE59A4B.toInt(),
                accentRain = 0xFFFCD39A.toInt(),
                semanticCpu = 0xFF4ADE80.toInt(),
                semanticGpu = 0xFFC4E855.toInt(),
                semanticRam = 0xFFC4B5FD.toInt(),
                semanticDisk = 0xFFB8A89A.toInt(),
                semanticNetUp = 0xFF7DD3FC.toInt(),
                semanticNetDown = 0xFFFBBF24.toInt(),
                badgeFill = 0x29F5B971,
                badgeStroke = 0x58F5B971,
                badgeText = 0xFFFEEBD0.toInt(),
                levelWarn = 0xFFF59E0B.toInt(),
                levelCrit = 0xFFF87171.toInt(),
                statusOnline = 0xFF4ADE80.toInt(),
                scrim = 0xCC0D0907.toInt(),
                standbyTime = 0xFFEAD7C0.toInt(),
                standbySub = 0xFF8C7662.toInt(),
                flipCardFill = 0xFF1F1713.toInt(),
                flipCardBorder = 0x3CFDE6B8,
            )

        val HEURE_BLEUE =
            ThemePalette(
                id = ID_HEURE_BLEUE,
                isLight = false,
                bgTop = 0xFF0C1028.toInt(),
                bgMid = 0xFF181F4A.toInt(),
                bgBottom = 0xFF090B1C.toInt(),
                orbTopLeft = 0x5C6366F1,
                orbBottomRight = 0x4238BDF8,
                surfaceTop = 0xBF252E60.toInt(),
                surfaceBottom = 0xCC151B3C.toInt(),
                surfaceElevated = 0xB81D244D.toInt(),
                surfacePressed = 0xD8323D7C.toInt(),
                pillTop = 0xC82A3466.toInt(),
                pillBottom = 0xD6181E42.toInt(),
                pillRim = 0x4CE0E7FF,
                border = 0x38BAC6FF,
                borderActive = 0x6EA5B4FC,
                rimTopLeft = 0x72E0E7FF,
                rimMid = 0x2AA5B4FC,
                rimBottomRight = 0x3AC4B5FD,
                specularTop = 0x4CE0E7FF,
                sheenTop = 0x26E0E7FF,
                track = 0x2CA5B4FC,
                textPrimary = 0xFFF2F4FF.toInt(),
                textSecondary = 0xFFC1C9EC.toInt(),
                textDim = 0xFF929CC9.toInt(),
                accentMoon = 0xFFA5B4FC.toInt(),
                accentSky = 0xFF818CF8.toInt(),
                accentRain = 0xFFC4B5FD.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFBEF264.toInt(),
                semanticRam = 0xFFC4B5FD.toInt(),
                semanticDisk = 0xFF9CA8C8.toInt(),
                semanticNetUp = 0xFF7DD3FC.toInt(),
                semanticNetDown = 0xFFFBBF24.toInt(),
                badgeFill = 0x29A5B4FC,
                badgeStroke = 0x5CA5B4FC,
                badgeText = 0xFFE0E7FF.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFFB7185.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xCC060814.toInt(),
                standbyTime = 0xFFD8DDFF.toInt(),
                standbySub = 0xFF6C76A8.toInt(),
                flipCardFill = 0xFF141936.toInt(),
                flipCardBorder = 0x3CE0E7FF,
            )

        val SEREIN =
            ThemePalette(
                id = ID_SEREIN,
                isLight = false,
                bgTop = 0xFF000000.toInt(),
                bgMid = 0xFF05080F.toInt(),
                bgBottom = 0xFF000000.toInt(),
                orbTopLeft = 0x2993C5FD,
                orbBottomRight = 0x1A94A3B8,
                surfaceTop = 0xD1121721.toInt(),
                surfaceBottom = 0xE0090C12.toInt(),
                surfaceElevated = 0xD60E121A.toInt(),
                surfacePressed = 0xE61A2230.toInt(),
                pillTop = 0xDC161C27.toInt(),
                pillBottom = 0xE60C0F16.toInt(),
                pillRim = 0x38CBD5E1,
                border = 0x24A0B2C8,
                borderActive = 0x5293C5FD,
                rimTopLeft = 0x57D6E4F4,
                rimMid = 0x1F94A3B8,
                rimBottomRight = 0x33CBD5E1,
                specularTop = 0x30D6E4F4,
                sheenTop = 0x1FD6E4F4,
                track = 0x2494A3B8,
                textPrimary = 0xFFEEF3FA.toInt(),
                textSecondary = 0xFFADC0D6.toInt(),
                textDim = 0xFF7F93AB.toInt(),
                accentMoon = 0xFF93C5FD.toInt(),
                accentSky = 0xFF60A5FA.toInt(),
                accentRain = 0xFF93C5FD.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFA3E635.toInt(),
                semanticRam = 0xFFA78BFA.toInt(),
                semanticDisk = 0xFF94A3B8.toInt(),
                semanticNetUp = 0xFF60A5FA.toInt(),
                semanticNetDown = 0xFFF59E0B.toInt(),
                badgeFill = 0x1F93C5FD,
                badgeStroke = 0x4293C5FD,
                badgeText = 0xFFDBEAFE.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFF06565.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xD9000000.toInt(),
                standbyTime = 0xFFC2D4EA.toInt(),
                standbySub = 0xFF546276.toInt(),
                flipCardFill = 0xFF0C1017.toInt(),
                flipCardBorder = 0x2EB4C6DC,
            )

        fun normalizeId(raw: String?): String =
            when (raw?.trim()?.lowercase()) {
                null,
                "",
                "dark",
                "system",
                "moonlight",
                ID_LUEUR -> ID_LUEUR
                "light",
                "dawn",
                ID_AUBE -> ID_AUBE
                "after_rain",
                ID_BRUINE -> ID_BRUINE
                "dusk_rain",
                ID_CREPUSCULE -> ID_CREPUSCULE
                "blue_hour",
                "starlight",
                ID_HEURE_BLEUE -> ID_HEURE_BLEUE
                "ink_rain",
                ID_SEREIN -> ID_SEREIN
                else -> ID_LUEUR
            }

        fun forId(raw: String?): ThemePalette =
            when (normalizeId(raw)) {
                ID_AUBE -> AUBE
                ID_BRUINE -> BRUINE
                ID_CREPUSCULE -> CREPUSCULE
                ID_HEURE_BLEUE -> HEURE_BLEUE
                ID_SEREIN -> SEREIN
                else -> LUEUR
            }
    }
}
