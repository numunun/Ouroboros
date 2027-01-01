//go:build payload

package main

import _ "embed"

// 플러그인과 웹사이트(런처, 시작 화면 모드 포함). scripts/build_release.sh 가 넣는다.
//
//go:embed payload.zip
var payload []byte
