package main

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"

	"gocv.io/x/gocv"
)

func main() {
	testFile := "/Users/ashfaq/dev/qr-replace-go/images/nothing.png"
	newQRPath := "/Users/ashfaq/dev/qr-replace-go/qr/qr-12.png"

	outputPath := fmt.Sprintf("output/output_%s", filepath.Base(testFile))
	if err := replaceQR(testFile, newQRPath, outputPath); err != nil {
		fmt.Printf("Failed to process %s: %v\n", testFile, err)
	}
}

func replaceQR(sourcePath, newQRPath, outputPath string) error {
	img := gocv.IMRead(sourcePath, gocv.IMReadColor)
	defer img.Close()
	if img.Empty() {
		return fmt.Errorf("could not read source image")
	}

	newQR := gocv.IMRead(newQRPath, gocv.IMReadUnchanged)
	defer newQR.Close()
	if newQR.Empty() {
		return fmt.Errorf("could not read new QR image")
	}

	detector := gocv.NewQRCodeDetector()
	defer detector.Close()

	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray) //here we are converting the image from colour to grayscale

	// Detect QR code - properly initialize all Mats
	points := gocv.NewMat()
	defer points.Close()

	straightQR := gocv.NewMat()
	defer straightQR.Close()

	decodedData := detector.DetectAndDecode(gray, &points, &straightQR)

	if points.Empty() { // this means the basic gocv QR detection methond did not detect any QR
		// Try with adaptive thresholding
		adaptive := gocv.NewMat()
		defer adaptive.Close()
		gocv.AdaptiveThreshold(gray, &adaptive, 255, gocv.AdaptiveThresholdGaussian, gocv.ThresholdBinary, 11, 2)

		straightQR2 := gocv.NewMat()
		defer straightQR2.Close()
		decodedData = detector.DetectAndDecode(adaptive, &points, &straightQR2)

		if points.Empty() {
			// Try with inverted image (colour inversion)
			inverted := gocv.NewMat()
			defer inverted.Close()
			gocv.BitwiseNot(gray, &inverted)

			straightQR3 := gocv.NewMat()
			defer straightQR3.Close()
			decodedData = detector.DetectAndDecode(inverted, &points, &straightQR3)

			if points.Empty() {
				return fmt.Errorf("no QR code detected")
			}
			fmt.Println("QR detected using strategy: Inverted")
		} else {
			fmt.Println("QR detected using strategy: Adaptive Threshold")
		}
	} else {
		fmt.Println("QR detected using strategy: Standard Grayscale")
	}

	fmt.Printf("Detected QR Data: %s\n", decodedData)

	// Extract corner points
	dstPoints := make([]image.Point, 4)
	for i := 0; i < 4; i++ {
		dstPoints[i] = image.Point{
			X: int(points.GetFloatAt(0, i*2)),
			Y: int(points.GetFloatAt(0, i*2+1)),
		}
	}

	// Create mask for inpainting
	mask := gocv.NewMatWithSize(img.Rows(), img.Cols(), gocv.MatTypeCV8UC1)
	defer mask.Close()
	mask.SetTo(gocv.NewScalar(0, 0, 0, 0))

	// Fill polygon with white
	ptsVector := gocv.NewPointsVector()
	defer ptsVector.Close()
	pts := gocv.NewPointVector()
	defer pts.Close()
	for _, pt := range dstPoints {
		pts.Append(pt)
	}
	ptsVector.Append(pts)
	gocv.FillPoly(&mask, ptsVector, color.RGBA{255, 255, 255, 255})

	// Dilate mask
	kernel := gocv.GetStructuringElement(gocv.MorphRect, image.Pt(5, 5))
	defer kernel.Close()

	maskDilated := gocv.NewMat()
	defer maskDilated.Close()
	gocv.DilateWithParams(mask, &maskDilated, kernel, image.Pt(-1, -1), 3,
		gocv.BorderConstant, color.RGBA{0, 0, 0, 0})

	// Inpaint to remove old QR
	imgInpainted := gocv.NewMat()
	defer imgInpainted.Close()
	gocv.Inpaint(img, maskDilated, &imgInpainted, 7, gocv.Telea)

	// Check background brightness
	grayBg := gocv.NewMat()
	defer grayBg.Close()
	gocv.CvtColor(imgInpainted, &grayBg, gocv.ColorBGRToGray)

	meanBrightness := grayBg.Mean().Val1
	fmt.Printf("Background Brightness: %.2f (Threshold: 100)\n", meanBrightness)

	// Separate QR image and alpha channel
	var qrImg, qrAlpha gocv.Mat
	if newQR.Channels() == 4 {
		channels := gocv.Split(newQR)
		defer func() {
			for i := range channels {
				channels[i].Close()
			}
		}()

		qrImg = gocv.NewMat()
		defer qrImg.Close()
		gocv.Merge([]gocv.Mat{channels[0], channels[1], channels[2]}, &qrImg)

		qrAlpha = channels[3].Clone()
		defer qrAlpha.Close()
	} else {
		qrImg = newQR.Clone()
		defer qrImg.Close()

		qrAlpha = gocv.NewMatWithSize(newQR.Rows(), newQR.Cols(), gocv.MatTypeCV8UC1)
		defer qrAlpha.Close()
		qrAlpha.SetTo(gocv.NewScalar(255, 255, 255, 255))
	}

	// Invert QR if background is dark
	if meanBrightness < 100 {
		fmt.Println("Dark background detected. Inverting new QR code for visibility.")
		gocv.BitwiseNot(qrImg, &qrImg)
	}

	// Prepare perspective transform using PointVector
	srcPts := gocv.NewPointVector()
	defer srcPts.Close()

	srcPts.Append(image.Point{X: 0, Y: 0})
	srcPts.Append(image.Point{X: newQR.Cols(), Y: 0})
	srcPts.Append(image.Point{X: newQR.Cols(), Y: newQR.Rows()})
	srcPts.Append(image.Point{X: 0, Y: newQR.Rows()})

	// Convert destination points to PointVector
	dstPts := gocv.NewPointVector()
	defer dstPts.Close()

	for _, pt := range dstPoints {
		dstPts.Append(pt)
	}

	// Get perspective transform matrix
	matrix := gocv.GetPerspectiveTransform(srcPts, dstPts)
	defer matrix.Close()

	// Warp both QR image and alpha channel
	warpedQR := gocv.NewMat()
	defer warpedQR.Close()
	gocv.WarpPerspective(qrImg, &warpedQR, matrix, image.Pt(img.Cols(), img.Rows()))

	warpedAlpha := gocv.NewMat()
	defer warpedAlpha.Close()
	gocv.WarpPerspective(qrAlpha, &warpedAlpha, matrix, image.Pt(img.Cols(), img.Rows()))

	// Perform alpha blending
	result := alphaBlend(imgInpainted, warpedQR, warpedAlpha)
	defer result.Close()

	// Save result
	if !gocv.IMWrite(outputPath, result) {
		return fmt.Errorf("failed to write output image")
	}

	fmt.Printf("Success! Saved to %s\n", outputPath)
	return nil
}

func alphaBlend(background, foreground, alphaMask gocv.Mat) gocv.Mat {
	// Normalize alpha to 0.0-1.0
	alphaNorm := gocv.NewMat()
	defer alphaNorm.Close()
	alphaMask.ConvertTo(&alphaNorm, gocv.MatTypeCV32FC1)
	alphaNorm.DivideFloat(255.0)

	// Make alpha 3-channel
	alpha3Ch := gocv.NewMat()
	defer alpha3Ch.Close()
	alphaChannels := []gocv.Mat{alphaNorm.Clone(), alphaNorm.Clone(), alphaNorm.Clone()}
	defer func() {
		for i := range alphaChannels {
			alphaChannels[i].Close()
		}
	}()
	gocv.Merge(alphaChannels, &alpha3Ch)

	// Convert images to float32 for blending
	fg := gocv.NewMat()
	bg := gocv.NewMat()
	defer fg.Close()
	defer bg.Close()
	foreground.ConvertTo(&fg, gocv.MatTypeCV32FC3)
	background.ConvertTo(&bg, gocv.MatTypeCV32FC3)

	// Alpha blending: result = alpha*fg + (1-alpha)*bg
	alphaFg := gocv.NewMat()
	defer alphaFg.Close()
	gocv.Multiply(alpha3Ch, fg, &alphaFg)

	// (1 - alpha)
	oneMinusAlpha := gocv.NewMat()
	defer oneMinusAlpha.Close()
	ones := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(1.0, 1.0, 1.0, 0), alpha3Ch.Rows(), alpha3Ch.Cols(), gocv.MatTypeCV32FC3)
	defer ones.Close()
	gocv.Subtract(ones, alpha3Ch, &oneMinusAlpha)

	// (1 - alpha) * background
	oneMinusAlphaBg := gocv.NewMat()
	defer oneMinusAlphaBg.Close()
	gocv.Multiply(oneMinusAlpha, bg, &oneMinusAlphaBg)

	// Final blend
	blended := gocv.NewMat()
	defer blended.Close()
	gocv.Add(alphaFg, oneMinusAlphaBg, &blended)

	// Convert back to uint8
	result := gocv.NewMat()
	blended.ConvertTo(&result, gocv.MatTypeCV8UC3)

	return result
}
