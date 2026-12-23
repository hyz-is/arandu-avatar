package art

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// path flattens the d attribute into polylines in pixels. It reads the commands
// this package writes, in capitals (M L H V C S Q A Z); a relative command or any
// other letter is an error, so a path the drawing code changes to use one is
// caught by the tests and not drawn wrongly.
func (r *raster) path(a map[string]string, m affine) ([][]point, [4]float64, error) {
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	d := a["d"]
	var lines [][]point
	var line []point
	var cur, start, lastCtl point
	var lastCmd byte
	add := func(p point) {
		box = [4]float64{math.Min(box[0], p.x), math.Min(box[1], p.y), math.Max(box[2], p.x), math.Max(box[3], p.y)}
		line = append(line, r.device(m, p.x, p.y))
		cur = p
	}
	flush := func() {
		if len(line) > 1 {
			lines = append(lines, line)
		}
		line = nil
	}
	i := 0
	var cmd byte
	next := func() (float64, error) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		j := i
		if j < len(d) && (d[j] == '-' || d[j] == '+') {
			j++
		}
		for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.') {
			j++
		}
		if j == i {
			return 0, fmt.Errorf("art: path %q: a number was expected at %d", d, i)
		}
		v, err := strconv.ParseFloat(d[i:j], 64)
		i = j
		return v, err
	}
	read := func(n int) ([]float64, error) {
		out := make([]float64, n)
		for k := range out {
			v, err := next()
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	// curve flattens a cubic Bezier from cur through the controls to end.
	curve := func(c1, c2, end point) {
		p0 := cur
		steps := max(8, int((math.Hypot(c1.x-p0.x, c1.y-p0.y)+math.Hypot(c2.x-c1.x, c2.y-c1.y)+math.Hypot(end.x-c2.x, end.y-c2.y))*r.scale/2))
		for k := 1; k <= steps; k++ {
			t := float64(k) / float64(steps)
			u := 1 - t
			add(point{
				u*u*u*p0.x + 3*u*u*t*c1.x + 3*u*t*t*c2.x + t*t*t*end.x,
				u*u*u*p0.y + 3*u*u*t*c1.y + 3*u*t*t*c2.y + t*t*t*end.y,
			})
		}
		lastCtl = c2
	}
	for {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i >= len(d) {
			break
		}
		if c := d[i]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			cmd = c
			i++
		} else if cmd == 'Z' || cmd == 0 {
			return nil, box, fmt.Errorf("art: path %q: stray number at %d", d, i)
		} else if cmd == 'M' {
			cmd = 'L'
		}
		switch cmd {
		case 'M':
			flush()
			v, err := read(2)
			if err != nil {
				return nil, box, err
			}
			start = point{v[0], v[1]}
			add(start)
		case 'L':
			v, err := read(2)
			if err != nil {
				return nil, box, err
			}
			add(point{v[0], v[1]})
		case 'H':
			v, err := read(1)
			if err != nil {
				return nil, box, err
			}
			add(point{v[0], cur.y})
		case 'V':
			v, err := read(1)
			if err != nil {
				return nil, box, err
			}
			add(point{cur.x, v[0]})
		case 'C':
			v, err := read(6)
			if err != nil {
				return nil, box, err
			}
			curve(point{v[0], v[1]}, point{v[2], v[3]}, point{v[4], v[5]})
		case 'S':
			v, err := read(4)
			if err != nil {
				return nil, box, err
			}
			c1 := cur
			if lastCmd == 'C' || lastCmd == 'S' {
				c1 = point{2*cur.x - lastCtl.x, 2*cur.y - lastCtl.y}
			}
			curve(c1, point{v[0], v[1]}, point{v[2], v[3]})
		case 'Q':
			v, err := read(4)
			if err != nil {
				return nil, box, err
			}
			p0, q := cur, point{v[0], v[1]}
			end := point{v[2], v[3]}
			curve(point{p0.x + 2*(q.x-p0.x)/3, p0.y + 2*(q.y-p0.y)/3}, point{end.x + 2*(q.x-end.x)/3, end.y + 2*(q.y-end.y)/3}, end)
		case 'A':
			v, err := read(7)
			if err != nil {
				return nil, box, err
			}
			r.arc(cur, v, add)
		case 'Z':
			if len(line) > 0 {
				line = append(line, line[0])
			}
			cur = start
			flush()
		default:
			return nil, box, fmt.Errorf("art: path %q: cannot draw the command %q", d, string(cmd))
		}
		lastCmd = cmd
	}
	flush()
	if strings.TrimSpace(d) == "" || len(lines) == 0 {
		return nil, box, fmt.Errorf("art: empty path %q", d)
	}
	return lines, box, nil
}

// arc flattens the elliptical arc "rx ry rotation large sweep x y" from p0, by
// the conversion from endpoints to the centre the SVG specification gives.
func (r *raster) arc(p0 point, v []float64, add func(point)) {
	rx, ry, rot := math.Abs(v[0]), math.Abs(v[1]), v[2]*math.Pi/180
	large, sweep := v[3] != 0, v[4] != 0
	end := point{v[5], v[6]}
	if p0 == end {
		return
	}
	if rx == 0 || ry == 0 {
		add(end)
		return
	}
	cos, sin := math.Cos(rot), math.Sin(rot)
	dx, dy := (p0.x-end.x)/2, (p0.y-end.y)/2
	x1, y1 := cos*dx+sin*dy, -sin*dx+cos*dy
	// Grow the radii when they cannot reach the end.
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		s := math.Sqrt(l)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	k := 0.0
	if den != 0 && num > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	cxp, cyp := k*rx*y1/ry, -k*ry*x1/rx
	cx := cos*cxp - sin*cyp + (p0.x+end.x)/2
	cy := sin*cxp + cos*cyp + (p0.y+end.y)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	theta := angle(1, 0, (x1-cxp)/rx, (y1-cyp)/ry)
	delta := angle((x1-cxp)/rx, (y1-cyp)/ry, (-x1-cxp)/rx, (-y1-cyp)/ry)
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	} else if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	steps := max(8, int(math.Abs(delta)*math.Max(rx, ry)*r.scale/2))
	for i := 1; i <= steps; i++ {
		a := theta + delta*float64(i)/float64(steps)
		sa, ca := math.Sincos(a)
		add(point{cx + cos*rx*ca - sin*ry*sa, cy + sin*rx*ca + cos*ry*sa})
	}
}
