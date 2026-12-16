package card

import "fmt"

// 数え上げの時間。
const (
	countPeriod = 12.0 // 数え上げを繰り返す間隔（秒）
	countFrame  = 0.06 // 途中の値1つを表示する時間（秒）
	countFrames = 30   // 途中の値の数
)

// countStyle は数え上げのスタイルを返す。途中の値は順に1つずつ表示し、終わると確定値だけを残す。
// アニメーションが動かない環境では、途中の値は隠れたままで確定値だけが見える。
func countStyle() string {
	return fmt.Sprintf(`<style>.step{opacity:0;animation:step %[1]gs steps(1) infinite}.final{animation:final %[1]gs steps(1) infinite}`+
		`@keyframes step{0%%{opacity:1}%.3[2]f%%{opacity:0}}@keyframes final{0%%{opacity:0}%.3[3]f%%{opacity:1}}`+
		`@media(prefers-reduced-motion:reduce){.step,.final{animation:none}}</style>`,
		countPeriod, countFrame/countPeriod*100, countFrame*countFrames/countPeriod*100)
}

// countValues は0から value の手前までの途中の値を返す。終わりに近づくほど増え方が緩やかになる。
func countValues(value int) []int {
	values := make([]int, countFrames)
	for i := range values {
		rest := 1 - float64(i)/countFrames
		values[i] = int(float64(value) * (1 - rest*rest*rest))
	}
	return values
}

// countUp は途中の値と確定値を draw で重ねて描き、0から数え上がるように見せる。
// 同じカードの中では、すべての数値が同時に始まり同時に終わる。countStyle を出力しておく必要がある。
func (c *canvas) countUp(value int, draw func(v int)) {
	for i, v := range countValues(value) {
		c.raw(`<g class="step" style="animation-delay:%.2fs">`, float64(i)*countFrame)
		draw(v)
		c.raw(`</g>`)
	}
	c.raw(`<g class="final">`)
	draw(value)
	c.raw(`</g>`)
}
