package runprogress

import (
	"math"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		name  string
		lines []string
		want  Progress
		done  float64
		ok    bool
	}{
		{"ultralytics", []string{
			"      Epoch    GPU_mem   box_loss   cls_loss   dfl_loss  Instances       Size",
			"     37/100      9.84G      1.123      1.456      1.011         57        640: 40% ━━━━╸─────── 162/405 9.8it/s 16.5s<24.8s",
		}, Progress{Epoch: 37, Epochs: 100, Pct: 40, HasPct: true, Left: "24.8s", Rate: "9.8it/s"}, .364, true},
		{"ultralytics with tqdm", []string{
			"      3/300      3.1G     1.2    1.4    1.0     57     640:  50%|█████     | 100/200 [00:12<00:13,  7.88it/s]",
		}, Progress{Epoch: 3, Epochs: 300, Pct: 50, HasPct: true, Left: "00:13", Rate: "7.88it/s"}, 2.5 / 300, true},
		{"validation after an epoch", []string{
			"     10/100      9.84G      1.123      1.456      1.011         57        640: 100% ━━━━━━━━━━━━ 405/405 9.8it/s 41.2s",
			"                 Class     Images  Instances      Box(P          R      mAP50  mAP50-95): 25% ━━━───────── 9/35 5.1it/s 1.8s<5.1s",
		}, Progress{Epoch: 10, Epochs: 100, Pct: 25, HasPct: true, Left: "5.1s", Rate: "5.1it/s"}, .1, true},
		{"tqdm alone", []string{"Converting labels:  64%|██████▍   | 4200/6471 [01:49<00:59, 38.40it/s]"},
			Progress{Pct: 64, HasPct: true, Left: "00:59", Rate: "38.40it/s"}, .64, true},
		{"slow tqdm, no estimate", []string{" 0%|          | 0/12 [00:00<?, ?it/s]"},
			Progress{HasPct: true}, 0, true},
		{"epochs without a bar", []string{"Epoch [3/10], Step [100/400], Loss: 0.31", "saved checkpoint"},
			Progress{Epoch: 3, Epochs: 10}, .2, true},
		{"lightning", []string{"Epoch 4/9:  50%|█████     | 20/40 [00:10<00:10,  2.00it/s, loss=0.1]"},
			Progress{Epoch: 4, Epochs: 9, Pct: 50, HasPct: true, Left: "00:10", Rate: "2.00it/s"}, 3.5 / 9, true},
		{"a load is no progress", []string{"| 30%   45C    P2   210W / 450W |   9984MiB / 24564MiB |     97%      Default |"}, Progress{}, 0, false},
		{"df is no progress", []string{"/dev/sda1       1.0T   60G  940G   6% /"}, Progress{}, 0, false},
		{"a prompt", []string{"demo@gpu:~/yolo-demo$ ls 1/2", ""}, Progress{}, 0, false},
	} {
		got, ok := Parse(tt.lines)
		if ok != tt.ok {
			t.Errorf("%s: ok %v", tt.name, ok)
		}
		done := got.Done()
		got.epochPct, got.epochHas = 0, false
		if got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
		if math.Abs(done-tt.done) > 1e-9 {
			t.Errorf("%s: done %v, want %v", tt.name, done, tt.done)
		}
	}
}
