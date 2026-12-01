from PIL import Image, ImageDraw

S = 1024
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(img)

# Rounded dark tile
d.rounded_rectangle([0, 0, S, S], radius=224, fill=(12, 16, 15, 255))
d.rounded_rectangle([18, 18, S - 18, S - 18], radius=208, outline=(255, 255, 255, 18), width=3)

# Orange ferry wave
d.arc([110, 470, 914, 900], start=200, end=340, fill=(255, 107, 53, 255), width=62)
d.arc([250, 560, 774, 860], start=200, end=340, fill=(255, 107, 53, 255), width=62)

# Mint arrow
d.line([190, 360, 790, 360], fill=(125, 226, 192, 255), width=54)
d.line([790, 360, 650, 220], fill=(125, 226, 192, 255), width=54)
d.line([790, 360, 650, 500], fill=(125, 226, 192, 255), width=54)

img.save("build/icon.png")
print("wrote build/icon.png")
