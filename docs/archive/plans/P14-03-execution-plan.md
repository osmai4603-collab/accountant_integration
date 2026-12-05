# خطة تنفيذ المهمة `P14-03` — إعداد حاويات النشر (`Dockerfile` و`Makefile`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع:** [P14-production-blockers-and-ci-cd.md](P14-production-blockers-and-ci-cd.md) · [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md)
- **التاريخ:** 2026-12-04
- **الحالة:** مكتملة

---

## 1. النطاق المنفذ

1. إنشاء `.dockerignore` لاستبعاد بيانات Git والوثائق والاختبارات والأسرار والحزم المحلية.
2. إنشاء [Dockerfile](../../../Dockerfile) متعدد المراحل:
   - مرحلة بناء واحدة تعتمد Go Alpine وتحمل الاعتماديات من الوحدات والمنطق.
   - هدف تشغيل مشترك يحتوي CA certificates وtzdata.
   - أهداف منفصلة `api` و`worker` و`admin`.
   - تشغيل جميع الأهداف كمستخدم غير جذري UID/GID `65532`.
3. إنشاء [Makefile](../../../Makefile) بأهداف البناء والاختبار والهجرة وصور Docker والفحص الأساسي.
4. توثيق أوامر الحاويات في [README.md](../../../README.md).
5. تحديث حالة المهمة P14-03 وتقارير الإغلاق.

## 2. أوامر القبول

- `make build`
- `make test`
- `make test-race`
- `make vet`
- `make docker-build`
- `make docker-smoke`

## 3. معايير القبول

- [x] بناء صور Docker الثلاث (`api` و`worker` و`admin`) بنجاح.
- [x] وجود شهادة CA في صور التشغيل.
- [x] تشغيل صور Docker بمستخدم UID/GID `65532`.
- [x] نجاح أهداف Makefile الأساسية.
- [x] توثيق نتيجة التنفيذ في تقرير ARD وتحديث الخطط.
