package dev.ondee.panel.ui

/**
 * Immutable zero-blur vector Liquid Glass color tokens for Ondée's 6 French sky-and-rain presets.
 * Light presets (Aube, Bruine) carry deepened semantic colors (>= 4.5:1) and automatically clamp
 * overly bright custom accent hex values for crisp readability on LX04 IPS displays.
 */
data class ThemePalette(
    val id: String,
    val isLight: Boolean,
    val bgTop: Int,
    val bgMid: Int,
    val bgBottom: Int,
    val surfaceTop: Int,
    val surfaceBottom: Int,
    val surfaceElevated: Int,
    val surfacePressed: Int,
    val border: Int,
    val borderActive: Int,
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
                bgTop = 0xFF0A0F1A.toInt(),
                bgMid = 0xFF0F1728.toInt(),
                bgBottom = 0xFF080C14.toInt(),
                surfaceTop = 0xFF1A243A.toInt(),
                surfaceBottom = 0xFF111828.toInt(),
                surfaceElevated = 0xFF1D2940.toInt(),
                surfacePressed = 0xFF253552.toInt(),
                border = 0xFF283650.toInt(),
                borderActive = 0xFF3F5980.toInt(),
                specularTop = 0x38E0F2FE,
                sheenTop = 0x16FFFFFF,
                track = 0xFF1C273B.toInt(),
                textPrimary = 0xFFEDF2F9.toInt(),
                textSecondary = 0xFF92A4BE.toInt(),
                textDim = 0xFF5C6D88.toInt(),
                accentMoon = 0xFF7DD3FC.toInt(),
                accentSky = 0xFF38BDF8.toInt(),
                accentRain = 0xFF67E8F9.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFA3E635.toInt(),
                semanticRam = 0xFFA78BFA.toInt(),
                semanticDisk = 0xFF94A3B8.toInt(),
                semanticNetUp = 0xFF38BDF8.toInt(),
                semanticNetDown = 0xFFF59E0B.toInt(),
                badgeFill = 0xFF1B2639.toInt(),
                badgeStroke = 0xFF2F405C.toInt(),
                badgeText = 0xFFCBD5E1.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFF06565.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xCC06080D.toInt(),
                standbyTime = 0xFFC8D8EC.toInt(),
                standbySub = 0xFF596A84.toInt(),
                flipCardFill = 0xFF141A24.toInt(),
                flipCardBorder = 0xFF283449.toInt(),
            )

        val AUBE =
            ThemePalette(
                id = ID_AUBE,
                isLight = true,
                bgTop = 0xFFE7EEF8.toInt(),
                bgMid = 0xFFF5F8FC.toInt(),
                bgBottom = 0xFFE1EBF7.toInt(),
                surfaceTop = 0xFFFCFDFE.toInt(),
                surfaceBottom = 0xFFF0F5FC.toInt(),
                surfaceElevated = 0xFFE8EFF9.toInt(),
                surfacePressed = 0xFFDCE6F5.toInt(),
                border = 0xFFC0D1E6.toInt(),
                borderActive = 0xFF8AA8CE.toInt(),
                specularTop = 0xE6FFFFFF.toInt(),
                sheenTop = 0x38FFFFFF,
                track = 0xFFD8E3F1.toInt(),
                textPrimary = 0xFF101B2D.toInt(),
                textSecondary = 0xFF475A75.toInt(),
                textDim = 0xFF73859E.toInt(),
                accentMoon = 0xFF0284C7.toInt(),
                accentSky = 0xFF0369A1.toInt(),
                accentRain = 0xFF0891B2.toInt(),
                semanticCpu = 0xFF047857.toInt(),
                semanticGpu = 0xFF4D7C0F.toInt(),
                semanticRam = 0xFF6D28D9.toInt(),
                semanticDisk = 0xFF475569.toInt(),
                semanticNetUp = 0xFF0369A1.toInt(),
                semanticNetDown = 0xFFB45309.toInt(),
                badgeFill = 0xFFE5EDF8.toInt(),
                badgeStroke = 0xFFB8CBE2.toInt(),
                badgeText = 0xFF28384F.toInt(),
                levelWarn = 0xFFB45309.toInt(),
                levelCrit = 0xFFDC2626.toInt(),
                statusOnline = 0xFF047857.toInt(),
                scrim = 0x990F172A.toInt(),
                standbyTime = 0xFFDCE6F2.toInt(),
                standbySub = 0xFF68788E.toInt(),
                flipCardFill = 0xFF161D28.toInt(),
                flipCardBorder = 0xFF2C394E.toInt(),
            )

        val BRUINE =
            ThemePalette(
                id = ID_BRUINE,
                isLight = true,
                bgTop = 0xFFD8ECF3.toInt(),
                bgMid = 0xFFECF6FA.toInt(),
                bgBottom = 0xFFD2E7F0.toInt(),
                surfaceTop = 0xFFF7FCFF.toInt(),
                surfaceBottom = 0xFFE7F3F9.toInt(),
                surfaceElevated = 0xFFDFEFF7.toInt(),
                surfacePressed = 0xFFD0E7F2.toInt(),
                border = 0xFFA6CBD9.toInt(),
                borderActive = 0xFF6EA5BA.toInt(),
                specularTop = 0xEBFFFFFF.toInt(),
                sheenTop = 0x3CFFFFFF,
                track = 0xFFCDE3ED.toInt(),
                textPrimary = 0xFF0D2230.toInt(),
                textSecondary = 0xFF3E5D70.toInt(),
                textDim = 0xFF668598.toInt(),
                accentMoon = 0xFF0E7490.toInt(),
                accentSky = 0xFF0891B2.toInt(),
                accentRain = 0xFF0E7490.toInt(),
                semanticCpu = 0xFF047857.toInt(),
                semanticGpu = 0xFF3F6212.toInt(),
                semanticRam = 0xFF6D28D9.toInt(),
                semanticDisk = 0xFF334155.toInt(),
                semanticNetUp = 0xFF0E7490.toInt(),
                semanticNetDown = 0xFFB45309.toInt(),
                badgeFill = 0xFFDBEDF5.toInt(),
                badgeStroke = 0xFF9AC3D4.toInt(),
                badgeText = 0xFF1A3A4A.toInt(),
                levelWarn = 0xFFB45309.toInt(),
                levelCrit = 0xFFB91C1C.toInt(),
                statusOnline = 0xFF047857.toInt(),
                scrim = 0x990D2230.toInt(),
                standbyTime = 0xFFC7E4EE.toInt(),
                standbySub = 0xFF597989.toInt(),
                flipCardFill = 0xFF111F27.toInt(),
                flipCardBorder = 0xFF233D4B.toInt(),
            )

        val CREPUSCULE =
            ThemePalette(
                id = ID_CREPUSCULE,
                isLight = false,
                bgTop = 0xFF161210.toInt(),
                bgMid = 0xFF221915.toInt(),
                bgBottom = 0xFF120E0C.toInt(),
                surfaceTop = 0xFF2B211C.toInt(),
                surfaceBottom = 0xFF1E1713.toInt(),
                surfaceElevated = 0xFF352922.toInt(),
                surfacePressed = 0xFF42332A.toInt(),
                border = 0xFF47372D.toInt(),
                borderActive = 0xFF6E5443.toInt(),
                specularTop = 0x36FDE0B2,
                sheenTop = 0x16FFE4C4,
                track = 0xFF322620.toInt(),
                textPrimary = 0xFFF5EFE8.toInt(),
                textSecondary = 0xFFB5A393.toInt(),
                textDim = 0xFF7D6D60.toInt(),
                accentMoon = 0xFFF5B971.toInt(),
                accentSky = 0xFFE59A4B.toInt(),
                accentRain = 0xFFFCD39A.toInt(),
                semanticCpu = 0xFF4ADE80.toInt(),
                semanticGpu = 0xFFC4E855.toInt(),
                semanticRam = 0xFFC4B5FD.toInt(),
                semanticDisk = 0xFFB8A89A.toInt(),
                semanticNetUp = 0xFF7DD3FC.toInt(),
                semanticNetDown = 0xFFFBBF24.toInt(),
                badgeFill = 0xFF30241E.toInt(),
                badgeStroke = 0xFF4E3C31.toInt(),
                badgeText = 0xFFE5D7C8.toInt(),
                levelWarn = 0xFFF59E0B.toInt(),
                levelCrit = 0xFFF87171.toInt(),
                statusOnline = 0xFF4ADE80.toInt(),
                scrim = 0xCC0D0907.toInt(),
                standbyTime = 0xFFE6D3BC.toInt(),
                standbySub = 0xFF7E6C59.toInt(),
                flipCardFill = 0xFF1E1713.toInt(),
                flipCardBorder = 0xFF3E3027.toInt(),
            )

        val HEURE_BLEUE =
            ThemePalette(
                id = ID_HEURE_BLEUE,
                isLight = false,
                bgTop = 0xFF0C0F24.toInt(),
                bgMid = 0xFF171D42.toInt(),
                bgBottom = 0xFF090B1A.toInt(),
                surfaceTop = 0xFF1F264C.toInt(),
                surfaceBottom = 0xFF141935.toInt(),
                surfaceElevated = 0xFF262F5C.toInt(),
                surfacePressed = 0xFF303B70.toInt(),
                border = 0xFF333D72.toInt(),
                borderActive = 0xFF515FA8.toInt(),
                specularTop = 0x3CE0E7FF,
                sheenTop = 0x18DDD6FE,
                track = 0xFF222952.toInt(),
                textPrimary = 0xFFEEF0FF.toInt(),
                textSecondary = 0xFF9BA4CC.toInt(),
                textDim = 0xFF646E9B.toInt(),
                accentMoon = 0xFFA5B4FC.toInt(),
                accentSky = 0xFF818CF8.toInt(),
                accentRain = 0xFFC4B5FD.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFBEF264.toInt(),
                semanticRam = 0xFFC4B5FD.toInt(),
                semanticDisk = 0xFF9CA8C8.toInt(),
                semanticNetUp = 0xFF60A5FA.toInt(),
                semanticNetDown = 0xFFFBBF24.toInt(),
                badgeFill = 0xFF202752.toInt(),
                badgeStroke = 0xFF3B4682.toInt(),
                badgeText = 0xFFD8DDF7.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFFB7185.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xCC060814.toInt(),
                standbyTime = 0xFFCFD5F8.toInt(),
                standbySub = 0xFF646D99.toInt(),
                flipCardFill = 0xFF141936.toInt(),
                flipCardBorder = 0xFF2E376B.toInt(),
            )

        val SEREIN =
            ThemePalette(
                id = ID_SEREIN,
                isLight = false,
                bgTop = 0xFF000000.toInt(),
                bgMid = 0xFF030508.toInt(),
                bgBottom = 0xFF000000.toInt(),
                surfaceTop = 0xFF0E1219.toInt(),
                surfaceBottom = 0xFF080A0E.toInt(),
                surfaceElevated = 0xFF141922.toInt(),
                surfacePressed = 0xFF1C2330.toInt(),
                border = 0xFF1E2632.toInt(),
                borderActive = 0xFF334155.toInt(),
                specularTop = 0x26CBD5E1,
                sheenTop = 0x0FFFFFFF,
                track = 0xFF141A24.toInt(),
                textPrimary = 0xFFE4EAF2.toInt(),
                textSecondary = 0xFF8592A6.toInt(),
                textDim = 0xFF525E70.toInt(),
                accentMoon = 0xFF93C5FD.toInt(),
                accentSky = 0xFF60A5FA.toInt(),
                accentRain = 0xFF93C5FD.toInt(),
                semanticCpu = 0xFF34D399.toInt(),
                semanticGpu = 0xFFA3E635.toInt(),
                semanticRam = 0xFFA78BFA.toInt(),
                semanticDisk = 0xFF94A3B8.toInt(),
                semanticNetUp = 0xFF38BDF8.toInt(),
                semanticNetDown = 0xFFF59E0B.toInt(),
                badgeFill = 0xFF11161F.toInt(),
                badgeStroke = 0xFF222C3B.toInt(),
                badgeText = 0xFFCBD5E1.toInt(),
                levelWarn = 0xFFF5B041.toInt(),
                levelCrit = 0xFFF06565.toInt(),
                statusOnline = 0xFF34D399.toInt(),
                scrim = 0xD9000000.toInt(),
                standbyTime = 0xFFB0BCCB.toInt(),
                standbySub = 0xFF4B5566.toInt(),
                flipCardFill = 0xFF0C0F14.toInt(),
                flipCardBorder = 0xFF1E2632.toInt(),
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
