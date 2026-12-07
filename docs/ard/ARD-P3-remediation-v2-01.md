# سجل القرار والتنفيذ - P3-01 توحيد تنسيق المحرك

- التاريخ: 2026-12-08
- المهمة: P3-01
- الحالة: منفذة ومتحققة؛ معتمدة ضمن المرحلة P3
- النتائج المعمارية: ARCH-003

## التنفيذ

- أضيف [engine_executor.go](../../internal/orchestration/engine_executor.go) بمساعدين موحدين:
  - `submitWithCircuit` لفحص القاطع، مهلة Submit، وإطلاق probe عند نتيجة غامضة.
  - `lookupStatusWithTimeout` لمهلة الاستعلام وتصنيف حالة InProgress.
- استبدل مسارا [processor_engine.go](../../internal/orchestration/processor_engine.go) و[ufis_posting.go](../../internal/orchestration/ufis_posting.go) استدعاءات المحرك المكررة بالمساعدين.
- وثق [doc.go](../../internal/orchestration/doc.go) الإيقاف التدريجي لمسار P2 القديم تمهيداً لإزالته بعد اكتمال ترحيل UFIS.

## الأدلة

- نجح `go test ./internal/orchestration ./tests/contract`.
- نجحت اختبارات استئناف StatusLookup وSubmission timeout السابقة مع المساعد الموحد.
