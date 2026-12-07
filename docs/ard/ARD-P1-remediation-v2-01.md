# سجل القرار والتنفيذ - P1-01 فك اقتران Admin وWorker

- التاريخ: 2026-12-08
- المهمة: P1-01
- المرحلة: P1
- الحالة: منفذة ومتحققة؛ معتمدة ضمن المرحلة P1
- النتيجة المعمارية: ARCH-001

## التنفيذ والتحقق

- لا يوجد Ping لحالة المحرك في startup/readiness لـ [cmd/admin/main.go](../../cmd/admin/main.go).
- فشل ربط [cmd/worker/main.go](../../cmd/worker/main.go) قاتل عند تفعيل ENGINE_STATUS_AUTH_TOKEN واختباره موجود.
- مسار Replay يعيد 503 عند تعذر خدمة حالة المحرك، مع اختبار مستقل في [cmd/admin/main_test.go](../../cmd/admin/main_test.go).
- فحص جاهزية Admin مستقل عن حالة Worker.

## الأدلة

- نجح `go vet ./...`.
- نجح `go test -race -count=1 ./...`.
- نجحت حزم `./cmd/admin ./cmd/worker ./internal/admin ./tests/contract`.
