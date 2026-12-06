# `ARD-PA2-02` — مواءمة توثيق وضبط `RateLimiter` على مستوى Pod وIngress

- **التاريخ:** 2026-12-07
- **الحالة:** منفذة ومتحققة
- **المهمة:** `P2-02`
- **المرحلة:** `P2`
- **النتائج المعمارية:** `ARCH-003`, `ARCH-008`

## ملخص التنفيذ

أُضيف توثيق صريح يفرق بين حدين مستقلين لحماية HTTP:

- حد Ingress الموزع عبر `nginx.ingress.kubernetes.io/limit-rps: "100"` في [ingress.yaml](../../deploy/k8s/ingress.yaml).
- حد in-process محلي لكل Pod عبر `HTTP_RATE_LIMIT_RPS=20` و`HTTP_RATE_LIMIT_BURST=40` في [configmap.yaml](../../deploy/k8s/configmap.yaml) لـ `cmd/api` و`cmd/admin`.

بقيت القيم الافتراضية والمنطق البرمجي دون تغيير. عُرضت معادلة التحجيم التقريبية `N × HTTP_RATE_LIMIT_RPS` في [README.md](../../README.md)، مع توضيح أن حدود Pod غير موزعة وأن تشغيل خلف Load Balancer دون rate limiting عند Ingress يجعل الحد الفعال مجموع backstop المحلي لكل النسخ.

## الدليل والاختبارات

- تأكدت القراءة الساكنة أن القيم المحلية في ConfigMap، وحد Ingress الموزع في Ingress manifest هما المصدران الموثقان.
- أجريت فحص روابط Markdown عبر `python3 scripts/check_docs_links.py`.
- لم يتغير `internal/server/rate_limit.go` ولم تُضف Redis أو إعادة توزيع للحالة.

## حدود التحقق

لم تُشغّل مجموعة Kubernetes حية ولا يُضمن أن قيمة Ingress الافتراضية تعكس سياسة gateway في بيئة نشر خارج المثال المرفق. التحقق يثبت التوثيق وبنية YAML فقط ضمن نطاق P2-02.
