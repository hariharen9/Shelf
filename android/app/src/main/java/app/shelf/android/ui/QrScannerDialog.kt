package app.shelf.android.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.FlashlightOff
import androidx.compose.material.icons.outlined.FlashlightOn
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.ContextCompat
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import java.util.concurrent.Executors

@Composable
fun QrScannerDialog(
    onResult: (String) -> Unit,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    var hasPermission by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) ==
                PackageManager.PERMISSION_GRANTED
        )
    }
    val permLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        hasPermission = granted
    }

    LaunchedEffect(Unit) {
        if (!hasPermission) {
            permLauncher.launch(Manifest.permission.CAMERA)
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false
        )
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(ShelfColors.Bg)
        ) {
            if (hasPermission) {
                ModernQrCameraView(
                    onScanned = onResult,
                    onDismiss = onDismiss
                )
            } else {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(28.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(
                            modifier = Modifier.padding(24.dp),
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            Icon(
                                Icons.Outlined.QrCodeScanner,
                                contentDescription = null,
                                tint = ShelfColors.Accent,
                                modifier = Modifier.size(36.dp)
                            )
                            Spacer(Modifier.height(12.dp))
                            Text(
                                "Camera access needed",
                                color = ShelfColors.Text,
                                fontSize = 17.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Spacer(Modifier.height(6.dp))
                            Text(
                                "Allow camera permission to scan the QR code shown in Shelf on your PC.",
                                color = ShelfColors.Muted,
                                fontSize = 13.sp
                            )
                            Spacer(Modifier.height(16.dp))
                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Button(
                                    onClick = { permLauncher.launch(Manifest.permission.CAMERA) },
                                    shape = RoundedCornerShape(10.dp),
                                    colors = ButtonDefaults.buttonColors(
                                        containerColor = ShelfColors.Accent,
                                        contentColor = Color.Black
                                    )
                                ) {
                                    Text("Allow Camera", fontWeight = FontWeight.SemiBold)
                                }
                                OutlinedButton(
                                    onClick = onDismiss,
                                    shape = RoundedCornerShape(10.dp),
                                    border = BorderStroke(1.dp, ShelfColors.Border)
                                ) {
                                    Text("Cancel", color = ShelfColors.Text)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ModernQrCameraView(
    onScanned: (String) -> Unit,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val analyzerExecutor = remember { Executors.newSingleThreadExecutor() }
    var camera by remember { mutableStateOf<Camera?>(null) }
    var torchOn by remember { mutableStateOf(false) }
    var handled by remember { mutableStateOf(false) }

    DisposableEffect(Unit) {
        onDispose {
            analyzerExecutor.shutdown()
        }
    }

    val infiniteTransition = rememberInfiniteTransition(label = "scanLine")
    val scanProgress by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 2000, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "scanY"
    )

    Box(modifier = Modifier.fillMaxSize()) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { ctx ->
                val previewView = PreviewView(ctx).apply {
                    scaleType = PreviewView.ScaleType.FILL_CENTER
                }
                val cameraProviderFuture = ProcessCameraProvider.getInstance(ctx)
                cameraProviderFuture.addListener({
                    val cameraProvider = cameraProviderFuture.get()
                    val preview = Preview.Builder().build().also {
                        it.surfaceProvider = previewView.surfaceProvider
                    }
                    val analysis = ImageAnalysis.Builder()
                        .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                        .build()
                        .also { imageAnalysis ->
                            imageAnalysis.setAnalyzer(analyzerExecutor, QrAnalyzer { code ->
                                if (!handled) {
                                    handled = true
                                    previewView.post { onScanned(code) }
                                }
                            })
                        }

                    runCatching {
                        cameraProvider.unbindAll()
                        camera = cameraProvider.bindToLifecycle(
                            lifecycleOwner,
                            CameraSelector.DEFAULT_BACK_CAMERA,
                            preview,
                            analysis
                        )
                    }
                }, ContextCompat.getMainExecutor(ctx))
                previewView
            }
        )

        // Sleek dark overlay with rounded cutout + Shelf orange corner brackets
        Canvas(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer(compositingStrategy = CompositingStrategy.Offscreen)
        ) {
            drawRect(Color(0xA80B0B0C))

            val boxSize = minOf(size.width * 0.68f, 260.dp.toPx())
            val left = (size.width - boxSize) / 2f
            val top = (size.height - boxSize) / 2f - 20.dp.toPx()
            val radius = 22.dp.toPx()

            drawRoundRect(
                color = Color.Transparent,
                topLeft = Offset(left, top),
                size = Size(boxSize, boxSize),
                cornerRadius = CornerRadius(radius, radius),
                blendMode = BlendMode.Clear
            )

            // Animated subtle scan line inside frame
            val lineY = top + 18.dp.toPx() + (boxSize - 36.dp.toPx()) * scanProgress
            drawLine(
                brush = Brush.horizontalGradient(
                    colors = listOf(
                        Color.Transparent,
                        ShelfColors.Accent.copy(alpha = 0.85f),
                        Color.Transparent
                    ),
                    startX = left + 16.dp.toPx(),
                    endX = left + boxSize - 16.dp.toPx()
                ),
                start = Offset(left + 16.dp.toPx(), lineY),
                end = Offset(left + boxSize - 16.dp.toPx(), lineY),
                strokeWidth = 2.5.dp.toPx(),
                cap = StrokeCap.Round
            )

            // Orange corner brackets
            val arm = 28.dp.toPx()
            val stroke = 3.5.dp.toPx()
            val c = ShelfColors.Accent
            val right = left + boxSize
            val bottom = top + boxSize

            // Top-left
            drawLine(c, Offset(left, top + arm), Offset(left, top + 6.dp.toPx()), stroke, StrokeCap.Round)
            drawLine(c, Offset(left + 6.dp.toPx(), top), Offset(left + arm, top), stroke, StrokeCap.Round)
            // Top-right
            drawLine(c, Offset(right - arm, top), Offset(right - 6.dp.toPx(), top), stroke, StrokeCap.Round)
            drawLine(c, Offset(right, top + 6.dp.toPx()), Offset(right, top + arm), stroke, StrokeCap.Round)
            // Bottom-left
            drawLine(c, Offset(left, bottom - arm), Offset(left, bottom - 6.dp.toPx()), stroke, StrokeCap.Round)
            drawLine(c, Offset(left + 6.dp.toPx(), bottom), Offset(left + arm, bottom), stroke, StrokeCap.Round)
            // Bottom-right
            drawLine(c, Offset(right - arm, bottom), Offset(right - 6.dp.toPx(), bottom), stroke, StrokeCap.Round)
            drawLine(c, Offset(right, bottom - arm), Offset(right, bottom - 6.dp.toPx()), stroke, StrokeCap.Round)
        }

        // Top controls
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Surface(
                color = ShelfColors.Surface.copy(alpha = 0.85f),
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = CircleShape
            ) {
                Text(
                    text = "Scan PC QR",
                    color = ShelfColors.Text,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp)
                )
            }

            Spacer(Modifier.weight(1f))

            if (camera?.cameraInfo?.hasFlashUnit() == true) {
                Surface(
                    color = if (torchOn) ShelfColors.Accent else ShelfColors.Surface.copy(alpha = 0.85f),
                    border = BorderStroke(1.dp, if (torchOn) ShelfColors.Accent else ShelfColors.Border),
                    shape = CircleShape,
                    modifier = Modifier.size(42.dp),
                    onClick = {
                        torchOn = !torchOn
                        camera?.cameraControl?.enableTorch(torchOn)
                    }
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            if (torchOn) Icons.Outlined.FlashlightOn else Icons.Outlined.FlashlightOff,
                            contentDescription = "Flashlight",
                            tint = if (torchOn) Color.Black else ShelfColors.Text,
                            modifier = Modifier.size(20.dp)
                        )
                    }
                }
                Spacer(Modifier.width(10.dp))
            }

            Surface(
                color = ShelfColors.Surface.copy(alpha = 0.85f),
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = CircleShape,
                modifier = Modifier.size(42.dp),
                onClick = onDismiss
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        Icons.Outlined.Close,
                        contentDescription = "Close",
                        tint = ShelfColors.Text,
                        modifier = Modifier.size(20.dp)
                    )
                }
            }
        }

        // Bottom hint pill
        Box(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(bottom = 36.dp)
        ) {
            Surface(
                color = ShelfColors.Surface.copy(alpha = 0.88f),
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = CircleShape
            ) {
                Text(
                    text = "Point at the QR code in Shelf on your PC",
                    color = ShelfColors.Muted,
                    fontSize = 13.sp,
                    modifier = Modifier.padding(horizontal = 18.dp, vertical = 10.dp)
                )
            }
        }
    }
}

private class QrAnalyzer(private val onDecoded: (String) -> Unit) : ImageAnalysis.Analyzer {
    private val reader = MultiFormatReader().apply {
        setHints(
            mapOf(
                DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                DecodeHintType.TRY_HARDER to true
            )
        )
    }

    override fun analyze(image: ImageProxy) {
        try {
            val plane = image.planes.firstOrNull() ?: return
            val width = image.width
            val height = image.height
            val rowStride = plane.rowStride
            val buf = plane.buffer
            val data = ByteArray(width * height)

            if (rowStride == width) {
                buf.get(data, 0, data.size)
            } else {
                val rowBuf = ByteArray(rowStride)
                for (r in 0 until height) {
                    buf.position(r * rowStride)
                    val toRead = minOf(rowStride, buf.remaining())
                    buf.get(rowBuf, 0, toRead)
                    System.arraycopy(rowBuf, 0, data, r * width, width)
                }
            }

            val source = PlanarYUVLuminanceSource(data, width, height, 0, 0, width, height, false)
            val bitmap = BinaryBitmap(HybridBinarizer(source))
            val result = reader.decodeWithState(bitmap)
            if (!result.text.isNullOrBlank()) {
                onDecoded(result.text.trim())
            }
        } catch (_: Exception) {
            // No QR in this frame
        } finally {
            reader.reset()
            image.close()
        }
    }
}
