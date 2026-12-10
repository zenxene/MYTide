package gpu

import "fmt"

// Summary describes the last scene built, for logs (MYGO_FRAME_STATS): how
// many instances in how many batches, how many ops were left out as covered,
// how many fills drew as opaque cores, and the batches of each class.
//
// Each class's line carries the pixels its instances cover, clipped to the
// batch's scissor rectangle: the area the GPU shades for that class, which is
// what a fill-bound device spends its frame on. A window is a million pixels,
// so a class past that count is one that pays for the whole window.
func (b *Builder) Summary() string {
	var classes, areas [NumClasses]int64
	opaque := 0
	for i := range b.Batches {
		bt := &b.Batches[i]
		classes[bt.Class]++
		if bt.Opaque {
			opaque++
		}
		for j := bt.Start; j < bt.Start+bt.Count && j < len(b.Instances); j++ {
			in := &b.Instances[j]
			areas[bt.Class] += covered(in.Rect, bt.Scissor)
		}
	}
	return fmt.Sprintf("%d instances in %d batches (%d opaque; by class general %d, plain %d, fill %d, shadow %d, glyph %d, subpixel %d, image %d; shaded pixels general %d, plain %d, fill %d, shadow %d, glyph %d, subpixel %d, image %d), %d ops culled, %d opaque cores%s",
		len(b.Instances), len(b.Batches), opaque, classes[ClassGeneral], classes[ClassPlain], classes[ClassFill], classes[ClassShadow], classes[ClassGlyph],
		classes[ClassSubpixel], classes[ClassImage],
		areas[ClassGeneral], areas[ClassPlain], areas[ClassFill], areas[ClassShadow], areas[ClassGlyph], areas[ClassSubpixel], areas[ClassImage],
		b.Culled, b.OpaqueCores, b.bigBatches())
}

// bigBatches names the batches that shade a large part of the window, largest
// first: the fills a fill-bound frame spends its time on. A batch under a
// tenth of the window is left out, and so is the count of the rest.
func (b *Builder) bigBatches() string {
	type row struct {
		i      int
		area   int64
		class  Class
		rect   [4]float32
		opaque bool
	}
	var rows []row
	var total int64
	for i := range b.Batches {
		bt := &b.Batches[i]
		var a int64
		for j := bt.Start; j < bt.Start+bt.Count && j < len(b.Instances); j++ {
			a += covered(b.Instances[j].Rect, bt.Scissor)
		}
		total += a
		if a < 100000 {
			continue
		}
		rows = append(rows, row{i, a, bt.Class, b.Instances[bt.Start].Rect, bt.Opaque})
	}
	if len(rows) == 0 {
		return ""
	}
	// Largest first, by insertion: a frame has a handful of them.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j].area > rows[j-1].area; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
	out := fmt.Sprintf("; the %d biggest of %d batches, of %d px shaded", len(rows), len(b.Batches), total)
	for _, r := range rows {
		core := ""
		if r.opaque {
			core = " opaque"
		}
		out += fmt.Sprintf("; #%d %s %.0f,%.0f %.0fx%.0f %dpx%s", r.i, className(r.class),
			r.rect[0], r.rect[1], r.rect[2], r.rect[3], r.area, core)
	}
	return out
}

// className names a class as the log spells it.
func className(c Class) string {
	switch c {
	case ClassPlain:
		return "plain"
	case ClassFill:
		return "fill"
	case ClassShadow:
		return "shadow"
	case ClassGlyph:
		return "glyph"
	case ClassSubpixel:
		return "subpixel"
	case ClassImage:
		return "image"
	}
	return "general"
}

// covered is how many pixels of the instance rectangle r lie within sc, the
// scissor rectangle its batch draws in.
func covered(r [4]float32, sc Scissor) int64 {
	x0, y0 := float64(r[0]), float64(r[1])
	x1, y1 := x0+float64(r[2]), y0+float64(r[3])
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	x0 = maxf(x0, float64(sc.Left))
	y0 = maxf(y0, float64(sc.Top))
	x1 = minf(x1, float64(sc.Right))
	y1 = minf(y1, float64(sc.Bottom))
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	return int64((x1 - x0) * (y1 - y0))
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
