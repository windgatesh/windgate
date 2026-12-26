package silk

import (
	"image"
	"math"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	sparkKept   = 0.38
	sparkLevels = 10
	sparkSizes  = 4
	sparkFaint  = 0.05
	sparkPower  = 1.15
	sparkSoft   = 1.5
	driftAcross = -3.6
	driftDown   = -1.35
	fullTurn    = 2 * math.Pi
	gamma       = 2.2
)

type sparkLayer struct {
	pitch          unit.Dp
	speed, gain    float64
	reach          float64
	least          float64
	sharpness      int
	pointed        bool
	followsPointer float64
}

var sparkLayers = [...]sparkLayer{
	{pitch: 15, speed: 0.5, gain: 0.75, sharpness: 3, followsPointer: 0.012},
	{pitch: 27, speed: 1.05, gain: 0.45, reach: 5, sharpness: 5, pointed: true, followsPointer: 0.026},
	{pitch: 58, speed: 1.6, gain: 1, reach: 15, least: 0.10, sharpness: 5, pointed: true, followsPointer: 0.040},
}

type sparkKey struct {
	layer, size, level int
	scale              float32
}

var sparkImages sync.Map

func (silk *Silk) sparkle(gtx layout.Context, look Look, seconds float64) {
	if look.Sparks <= 0 {
		return
	}

	for index, layer := range sparkLayers {
		silk.scatter(gtx, look, index, layer, seconds)
	}
}

func (silk *Silk) scatter(gtx layout.Context, look Look, index int, layer sparkLayer, seconds float64) {
	size := gtx.Constraints.Max
	scale := gtx.Metric.PxPerDp
	pitch := float64(layer.pitch) * float64(scale)
	follow := layer.followsPointer * float64(size.Y)
	movedX := driftAcross*seconds*layer.speed*float64(scale) - float64(look.Pointer.X)*follow
	movedY := -driftDown*seconds*layer.speed*float64(scale) - float64(look.Pointer.Y)*follow

	for row := int(math.Floor(movedY / pitch)); float64(row)*pitch-movedY < float64(size.Y); row++ {
		for column := int(math.Floor(movedX / pitch)); float64(column)*pitch-movedX < float64(size.X); column++ {
			chance := chances(column, row, index)

			if chance[2] > sparkKept {
				continue
			}

			x := (float64(column)+0.34+0.32*chance[0])*pitch - movedX
			y := (float64(row)+0.34+0.32*chance[1])*pitch - movedY
			lit := max(silk.glowAt(x/float64(size.X), y/float64(size.Y)), layer.least*float64(look.Strength*look.Open*(1-look.Gone)))
			twinkle := math.Pow(swing(seconds*(0.6+1.5*chance[1])+chance[0]*fullTurn), float64(layer.sharpness))
			bright := lit * twinkle * layer.gain * float64(look.Sparks)

			if bright < sparkFaint {
				continue
			}

			sized := int(chance[3] * sparkSizes)
			level := min(int(math.Ceil(bright*sparkLevels)), sparkLevels)
			drawSpark(gtx.Ops, sparkImage(sparkKey{layer: index, size: sized, level: level, scale: scale}), f32.Pt(float32(x), float32(y)))
		}
	}
}

func (silk *Silk) glowAt(across, down float64) float64 {
	column := min(max(int(across*fieldWidth), 0), fieldWidth-1)
	row := min(max(int(down*fieldHeight), 0), fieldHeight-1)
	return float64(silk.field.glow[row][column])
}

func drawSpark(ops *op.Ops, spark paint.ImageOp, center f32.Point) {
	size := spark.Size()
	corner := center.Sub(layout.FPt(size).Div(2))
	defer op.Affine(f32.AffineId().Offset(corner)).Push(ops).Pop()
	defer clip.Rect{Max: size}.Push(ops).Pop()
	spark.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func sparkImage(key sparkKey) paint.ImageOp {
	if made, ok := sparkImages.Load(key); ok {
		return made.(paint.ImageOp)
	}

	made, _ := sparkImages.LoadOrStore(key, paint.NewImageOp(key.render()))
	return made.(paint.ImageOp)
}

func (key sparkKey) render() *image.RGBA {
	layer := sparkLayers[key.layer]
	sized := (float64(key.size) + 0.5) / sparkSizes
	bright := float64(key.level) / sparkLevels
	reach := max(layer.reach*(0.45+0.55*sized)*(0.4+0.6*bright), 2)
	half := int(math.Ceil(reach*float64(key.scale))) + 1
	img := image.NewRGBA(image.Rect(0, 0, 2*half, 2*half))

	for y := range 2 * half {
		for x := range 2 * half {
			awayX := math.Abs(float64(x)+0.5-float64(half)) / float64(key.scale)
			awayY := math.Abs(float64(y)+0.5-float64(half)) / float64(key.scale)
			light := layer.shine(awayX, awayY, reach) * bright * sparkPower * (0.6 + 0.4*sized)
			cover := math.Pow(1-math.Exp(-1.6*light), sparkSoft)
			pixel := img.Pix[img.PixOffset(x, y):][:pixelBytes]

			for channel, value := range brightTint.toward(tint{1, 1, 1}, 0.4) {
				pixel[channel] = uint8(math.Pow(cover*math.Pow(value, gamma), 1/gamma)*opaque + 0.5)
			}

			pixel[channels] = uint8(cover*opaque + 0.5)
		}
	}

	return img
}

func (layer sparkLayer) shine(awayX, awayY, reach float64) float64 {
	square := awayX*awayX + awayY*awayY

	if !layer.pointed {
		return math.Exp(-square * 1.5)
	}

	across := max(1-awayX/reach, 0) * math.Exp(-awayY*awayY*2.2)
	down := max(1-awayY/reach, 0) * math.Exp(-awayX*awayX*2.2)
	rays := (across + down) * (across + down)
	return 1.7*math.Exp(-square*0.55) + 0.75*rays + 0.10*smooth(1-math.Sqrt(square)/reach)
}

func chances(column, row, layer int) (chance [4]float64) {
	mixed := uint64(uint32(column))<<32 | uint64(uint32(row))
	mixed ^= uint64(layer+1) * 0x9e3779b97f4a7c15

	for index := range chance {
		mixed += 0x9e3779b97f4a7c15
		value := (mixed ^ mixed>>30) * 0xbf58476d1ce4e5b9
		value = (value ^ value>>27) * 0x94d049bb133111eb
		chance[index] = float64((value^value>>31)>>11) / (1 << 53)
	}

	return chance
}
