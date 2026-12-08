package app.atlas.server.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import app.atlas.server.R
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel
import kotlin.math.ceil

data class QrMatrix(
    val size: Int,
    val modules: BooleanArray
) {
    fun get(x: Int, y: Int): Boolean = modules[y * size + x]
}

/**
 * Generates a raw QR module grid (without bitmap scaling artifacts) using ZXing.
 * Safe to invoke in pure JVM unit tests without Android graphics dependencies.
 */
fun generateQrMatrix(content: String): QrMatrix? {
    val trimmed = content.trim()
    if (trimmed.isEmpty()) return null
    return runCatching {
        val hints = mapOf(
            EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.M,
            EncodeHintType.CHARACTER_SET to "UTF-8",
            EncodeHintType.MARGIN to 0
        )
        val bitMatrix = QRCodeWriter().encode(trimmed, BarcodeFormat.QR_CODE, 0, 0, hints)
        val w = bitMatrix.width
        val h = bitMatrix.height
        val dim = maxOf(w, h)
        val modules = BooleanArray(dim * dim)
        for (y in 0 until h) {
            for (x in 0 until w) {
                modules[y * dim + x] = bitMatrix.get(x, y)
            }
        }
        QrMatrix(size = dim, modules = modules)
    }.getOrNull()
}

@Composable
fun QrCodeDialog(
    title: String,
    subtitle: String,
    url: String,
    onCopy: () -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val matrix = remember(url) { generateQrMatrix(url) }

    Dialog(onDismissRequest = onDismiss) {
        Surface(
            shape = AtlasShapes.Card,
            color = colors.surface,
            border = BorderStroke(1.dp, colors.cardBorder),
            tonalElevation = 8.dp,
            modifier = Modifier.widthIn(max = 360.dp)
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier.padding(20.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = title,
                            color = colors.textPrimary,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        if (subtitle.isNotBlank()) {
                            Text(
                                text = subtitle,
                                color = colors.textSecondary,
                                fontSize = 12.sp
                            )
                        }
                    }
                    SmallIconButton(
                        icon = Icons.Rounded.Close,
                        contentDescription = stringResource(R.string.action_close),
                        onClick = onDismiss,
                        size = 34.dp
                    )
                }

                Spacer(modifier = Modifier.height(16.dp))

                // Always draw dark modules on a bright white quiet-zone card so any camera scans effortlessly.
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .background(Color.White, RoundedCornerShape(16.dp))
                        .padding(16.dp)
                ) {
                    if (matrix != null) {
                        Canvas(modifier = Modifier.size(216.dp)) {
                            val cell = size.width / matrix.size.toFloat()
                            val drawCell = ceil(cell.toDouble()).toFloat()
                            val moduleColor = Color(0xFF0A101D)
                            for (y in 0 until matrix.size) {
                                for (x in 0 until matrix.size) {
                                    if (matrix.get(x, y)) {
                                        drawRect(
                                            color = moduleColor,
                                            topLeft = Offset(x * cell, y * cell),
                                            size = Size(drawCell, drawCell)
                                        )
                                    }
                                }
                            }
                        }
                    } else {
                        Text(
                            text = stringResource(R.string.qr_error),
                            color = Color(0xFF0A101D),
                            fontSize = 13.sp,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.size(216.dp)
                        )
                    }
                }

                Spacer(modifier = Modifier.height(14.dp))

                SelectionContainer {
                    Text(
                        text = url,
                        color = colors.accent,
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                Spacer(modifier = Modifier.height(6.dp))

                Text(
                    text = stringResource(R.string.qr_hint),
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    textAlign = TextAlign.Center
                )

                Spacer(modifier = Modifier.height(16.dp))

                Row(
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    ActionPillButton(
                        text = stringResource(R.string.action_copy),
                        icon = Icons.Rounded.ContentCopy,
                        variant = ButtonVariant.PRIMARY,
                        onClick = onCopy,
                        modifier = Modifier.weight(1f)
                    )
                    ActionPillButton(
                        text = stringResource(R.string.action_close),
                        variant = ButtonVariant.SECONDARY,
                        onClick = onDismiss,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}
