import cv2
import numpy as np
import os

def replace_qr(source_img_path, new_qr_path, output_path):
    try:
        img = cv2.imread(source_img_path) # read source image
        new_qr = cv2.imread(new_qr_path) # read new QR image
    except Exception as e:
        print("Error reading images:", e)
        return
    # Converting to grayscale
    gray = cv2.cvtColor(img, cv2.COLOR_BGR2GRAY) # rgb to 8 bit grayscale
    # Detecting QR Code in the source image
    detector = cv2.QRCodeDetector()
    points = None
    # Define detection strategies to handle various QR code appearances
    strategies = [
        ("Standard Grayscale", gray),
        ("Adaptive Threshold", cv2.adaptiveThreshold(gray, 255, cv2.ADAPTIVE_THRESH_GAUSSIAN_C, cv2.THRESH_BINARY, 11, 2)),
        ("Inverted", cv2.bitwise_not(gray)), # Handle light QR on dark background
    ]
    for name, processed_img in strategies:
        try:
            data, points, _ = detector.detectAndDecode(processed_img)
            if points is not None:
                print(f"QR detected using strategy: {name}")
                break
        except Exception:
            continue
    if points is None:
        print("Error: No QR code detected in the source image.")
        return
    # Points typically come as shape (1, 4, 2), we need (4, 2)
    # Order is usually: Top-Left, Top-Right, Bottom-Right, Bottom-Left
    dst_points = points[0]
    # 3. Define the source points (corners of the NEW QR image)
    h, w, _ = new_qr.shape
    src_points = np.array([
        [0, 0],         # Top-Left
        [w, 0],         # Top-Right
        [w, h],         # Bottom-Right
        [0, h]          # Bottom-Left
    ], dtype=np.float32)
    # 4. Calculate Perspective Transform Matrix
    # This finds the math to map the rectangle (new QR) to the quad (detected QR space)
    matrix = cv2.getPerspectiveTransform(src_points, dst_points)
    # 5. Warp the new QR to fit the perspective of the old one
    # result_size matches the main image
    img_h, img_w, _ = img.shape
    warped_qr = cv2.warpPerspective(new_qr, matrix, (img_w, img_h))
    # 6. Create a mask to "cut out" the old QR area
    mask = np.zeros((img_h, img_w), dtype=np.uint8)
    cv2.fillConvexPoly(mask, dst_points.astype(np.int32), 255)
    # Invert mask (everything BUT the QR)
    mask_inv = cv2.bitwise_not(mask)
    # 7. Blend them
    # Black out the QR area in original image
    img_bg = cv2.bitwise_and(img, img, mask=mask_inv)
    # Take only the warped QR region
    qr_fg = cv2.bitwise_and(warped_qr, warped_qr, mask=mask)
    # Combine
    final_result = cv2.add(img_bg, qr_fg)
    # 8. Save/Show
    cv2.imwrite(output_path, final_result)
    print(f"Success! Saved to {output_path}")
    cv2.imshow("Original", img)
    cv2.imshow("Result", final_result)
    cv2.waitKey(0)
    cv2.destroyAllWindows()
if __name__ == "__main__":
    if not os.path.exists("/Users/dave1725/Projects/flam-projects/qr-detector/images/fnfubk0bv5uzq3dudw7ekewa.png"):
        print("Please provide a 'source_with_qr.jpg' and 'new_qr.png' to test!")
    else:
        replace_qr("/Users/dave1725/Projects/flam-projects/qr-detector/images/fnfubk0bv5uzq3dudw7ekewa.png", "/Users/dave1725/Projects/flam-projects/qr-detector/qr-12.png", "output.jpg")
