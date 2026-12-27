package main

import (
	"fmt"
	"image"
)

func canonicalExportImage() (*image.RGBA, error) {
	if base == nil || editor == 0 {
		return nil, fmt.Errorf("没有可导出的截图")
	}
	if active != nil {
		return nil, fmt.Errorf("请先完成当前标注再导出")
	}
	return canonicalImage(base, marks), nil
}
