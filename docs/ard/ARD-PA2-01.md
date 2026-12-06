# `ARD-PA2-01` — اختبارات حدود الاستيراد المعمارية في CI

- **التاريخ:** 2026-12-07
- **الحالة:** منفذة ومتحققة
- **المهمة:** `P2-01`
- **المرحلة:** `P2`
- **النتيجة المعمارية:** `ARCH-006`

## ملخص التنفيذ

أُنشئ [architecture_boundaries_test.go](../../tests/contract/architecture_boundaries_test.go) لفحص ملفات Go الإنتاجية تحت `cmd/` و`internal/` باستثناء ملفات الاختبار، باستخدام `go/parser` و`go/token`.

يفرض الاختبار ما يلي:

- حصر استيرادات `github.com/osmai4603-collab/accountant_engine/...` في `internal/engine/gateway`.
- منع استيراد حزم `internal/*` من `internal/contracts` و`internal/engine/port`.
- منع `internal/ingestion` من استيراد `internal/connectors`.
- منع `cmd/api` من استيراد `internal/orchestration` أو `internal/engine/gateway`.

كما أُضيفت خطوة صريحة إلى [ci.yml](../../.github/workflows/ci.yml) تشغّل اختبارات العقود مع race detection.

## دليل القبول

- نجح `go test -v -count=1 ./tests/contract`.
- نجح `go test -race -count=1 ./tests/contract`.
- نجح اختبار fixture الذي يحاكي استيراداً محظوراً من `cmd/api` إلى `internal/orchestration`.
- نجح `git diff --check`.

## حدود التحقق

لا يغيّر الإغلاق حزم الإنتاج. يقتصر النطاق على الاختبار المعماري، خطوة CI، وتحديث سجل تنفيذ الخطة.
