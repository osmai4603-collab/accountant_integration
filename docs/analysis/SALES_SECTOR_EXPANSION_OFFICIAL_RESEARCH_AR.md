# دراسة مرجعية من المصادر الرسمية حول إضافة قطاع المبيعات (`Sales Sector`) في منصة التكامل المحاسبي

- **تاريخ الإعداد:** 2026-12-06
- **المشروع:** `accountant_integration` (طبقة التكامل المحاسبي — UFIS)
- **الحالة:** معتمد كمرجع تصميم وتنفيذ لإضافة قطاع المبيعات (`sales`)
- **المراجع الداخلية المرتبطة:**
  - [INTEGRATION_PLATFORM_PRODUCTION_READINESS.md](../operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md) (الفجوتان `IPR-002` و`IPR-010` وبوابات التأهيل `Gate A`–`Gate G`)
  - [NORMALIZATION_OFFICIAL_RESEARCH_AR.md](./NORMALIZATION_OFFICIAL_RESEARCH_AR.md)
  - [VALIDATION_OFFICIAL_RESEARCH_AR.md](./VALIDATION_OFFICIAL_RESEARCH_AR.md)
  - [CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md](./CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md)
  - [IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md](./IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md)

---

## 1. الخلاصة التنفيذية وتحليل الفجوة الحالية

تغطي المنصة حالياً ثلاثة أحداث تجارية أولية صادرة عن نقاط البيع (`pos`) فقط:

- `commerce.sale.completed`
- `commerce.return.completed`
- `commerce.proforma.issued`

غير أن توسيع المنصة لاحتضان **قطاع مبيعات متكامل (`Sales Sector — Order-to-Cash / O2C`)** يخدم مبيعات الجملة (`B2B`) والتجزئة والقنوات المتعددة (`Omnichannel`) لا يقتصر على إضافة نوع حدث واحد، بل يتطلب معالجة الدورة الاقتصادية والمحاسبية الكاملة للمبيعات (تأكيد الطلب، التسليم/نقل السيطرة، الفوترة الضريبية، الإشعارات الدائنة والمدينة، والدفعات المقدمة من العملاء)، وهو ما يسد الفجوتين المفتوحتين `IPR-002` و`IPR-010` في [وثيقة الجاهزية الإنتاجية](../operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md).

تثبت هذه الدراسة، استناداً إلى المصادر المحاسبية والتنظيمية والهندسية الرسمية، أن إضافة قطاع المبيعات يجب أن تتم **عبر الامتداد التسجيلي (`Registry-Driven Extension`)** في طبقة التكامل دون تلويث قلب النظام بشروط قطاعية صلبة (`if/else`) ودون تجاوز حدود بوابة المحرك (`Engine Gateway ACL`).

---

## 2. التأصيل من المصادر المحاسبية والتنظيمية الرسمية

### 2.1 المعيار الدولي للتقرير المالي `IFRS 15` / `ASC 606` (الإيرادات من العقود مع العملاء)

يُعدّ معيار **IFRS 15** الصادر عن مجلس معايير المحاسبة الدولية (**IASB**) — ونظيره **ASC 606** الصادر عن **FASB** — المرجع المحاسبي الأعلى لتصميم أحداث قطاع المبيعات:

1. **نموذج الخطوات الخمس للاعتراف بالإيراد:**
   - **تحديد العقد والتزامات الأداء (`Performance Obligations`):** تأكيد أمر البيع (`sales.order.confirmed`) ينشئ التزاماً تعاقدياً غير معترف بإيراده بعد، لذا يكون أثره المحاسبي في `UFIS` صفراً (`0 impact / NO_IMPACT`) أو التزاماً تشغيلياً غير مرحّل.
   - **نقل السيطرة (`Transfer of Control`):** يُعترف بالإيراد عند انتقال السيطرة على السلعة أو الخدمة للعميل (نقطة زمنية محددة عند التسليم `sales.delivery.completed` أو إصدار الفاتورة النهائية `sales.invoice.posted` حسب شروط التسليم).
   - **سعر المعاملة والمقابل المتغير (`Variable Consideration`):** تُفصل الخصومات والحسومات التجارية بوضوح عن إجمالي السعر (`Subtotal` vs `Discount`) ولا تُخلط مع الضرائب.
   - **التزامات العقد والدفعات المقدمة (`Contract Liabilities`):** عند استلام دفعة مقدمة قبل نقل السيطرة (`sales.advance.received`)، يحظر `IFRS 15` الاعتراف بها كإيراد فوري، بل تُسجّل كـ **التزام عقد / إيراد مؤجل (`Deferred Revenue / Customer Advance`)** ثم تُسوّى عند الفوترة والتسليم.
   - **التزامات الاسترداد (`Refund Liabilities`):** المرتجعات والإشعارات الدائنة (`sales.credit_note.issued`) تُعالج كعكس/تخفيض للإيراد والضريبة أو مقابل إيرادات مرتجعة (`Contra-Revenue`).

### 2.2 المعيار الدولي للمحاسبة `IAS 2` (المخزون وتكلفة البضاعة المباعة)

وفق **IAS 2 (IASB)** الفقرة 34، عندما تُباع البضاعة، يجب الاعتراف بالقيمة الدفترية للمخزون كمصروف (**تكلفة البضاعة المباعة — `COGS`**) في نفس الفترة التي يُعترف فيها بالإيراد المرتبط بها.

- **التطبيق في `UFIS`:** يدعم محرك الاشتقاق (`0 / 1 / N`) في `accountant_integration` توليد عدة آثار اقتصادية من حدث بيع أو تسليم واحد (أثر الإيراد + أثر الضريبة + أثر تكلفة البضاعة المباعة والمخزون) دون الحاجة لإرسال أحداث متعارضة من النظام الخارجي.

### 2.3 معايير الفوترة الإلكترونية وضريبة القيمة المضافة (`ZATCA Fatoora` و`OASIS UBL 2.1` و`EN 16931`)

تفرض الأنظمة الضريبية الرسمية — وعلى رأسها **متطلبات الفوترة الإلكترونية لهيئة الزكاة والضريبة والجمارك (`ZATCA`)** المبنية على معيار **OASIS UBL 2.1** والمواصفة الأوروبية **EN 16931 / PEPPOL BIS Billing 3.0** — التمييز الصارم بين أنواع المستندات في قطاع المبيعات:

| نوع المستند في `UBL 2.1 / ZATCA` | الرمز المعياري (`InvoiceTypeCode`) | الحدث المقابل في قطاع المبيعات (`sales`) | الأثر المحاسبي القياسي |
| --- | --- | --- | --- |
| فاتورة ضريبية / مبسطة (`Tax / Simplified Invoice`) | `388` | `sales.invoice.posted` | ذمم مدينة/نقدية (مدين) ← إيرادات + ضريبة قيمة مضافة مستحقة (دائن) |
| إشعار دائن (`Credit Note`) | `381` | `sales.credit_note.issued` | مرتجعات/خصم مسموح به + ضريبة مستحقة (مدين) ← ذمم مدينة/نقدية (دائن) |
| إشعار مدين (`Debit Note`) | `383` | `sales.debit_note.issued` | ذمم مدينة (مدين) ← إيرادات إضافية/فروقات + ضريبة قيمة مضافة (دائن) |
| فاتورة دفعة مقدمة (`Prepayment Invoice`) | `386` | `sales.advance.received` | نقدية/بنك (مدين) ← دفعات مقدمة من العملاء/إيراد مؤجل + ضريبة الدفعة المقدمة (دائن) |

كما تفرض معايير **ISO 4217** دقة الكسور العشرية للعملات (`2` للريال والدولار، `3` للدينار الكويتي والبحريني، `0` للين الياباني)، وتفرض معايير **UN/CEFACT Recommendation No. 20 / UCUM** توحيد رموز وحدات القياس (`PCE`, `KGM`, `LTR`, `each`).

---

## 3. التأصيل من المصادر الهندسية والمعمارية الرسمية

1. **غلاف الأحداث وتسمية العقود — `CNCF CloudEvents v1.0`:**
   - تُصنَّف أحداث قطاع المبيعات تحت مصدر موحد `source_system = "sales"` وبأسماء أحداث دلالية بصيغة `<domain>.<entity>.<past_action>` (مثل `sales.invoice.posted`) مع إصدار عقد صريح `schema_version = "1.0"`.
2. **سجل المخططات والتوافقية — `Confluent Schema Registry`:**
   - تخضع عقود المبيعات لسياسة توافق `BACKWARD_TRANSITIVE`؛ أي تعديل غير متوافق يُنشئ إصداراً جديداً (`2.0`) بالتوازي مع `1.0` في سجل المطبّع (`Registry`).
3. **الترجمة والنموذج القياسي — `Enterprise Integration Patterns (EIP)` و`DDD Anti-Corruption Layer`:**
   - يترجم مكون التطبيع (`internal/normalization`) حمولات أنظمة المبيعات الخارجية (`CRM / E-Commerce / B2B Sales`) إلى النموذج الاقتصادي الموحد (`contracts.EconomicEvent`) دون أي تبعية لأسماء جداول أو حقول النظام الخارجي.
   - يحافظ المطبّع على **الارتباط المرجعي (`Provenance`)** عبر `Documents` و`SourceEventID` وفق معيار **W3C PROV-DM** و**OpenLineage**.
4. **التحقق المجمع غير الحاجز — `IETF RFC 9457` و`RFC 6901`:**
   - يتحقق `internal/validation` من التوازن الحسابي (`Subtotal - Discount + Tax = Total`) ودقة المال (`Money Pattern` لمارتن فاولر) ومؤشرات `JSON Pointer` لكل حدث مبيعات مسجل في `NewValidator()`.
5. **التوجيه القائم على المحتوى — `EIP Content-Based Router`:**
   - يوجّه `internal/routing.Selector` أحداث المبيعات المعتمدة إلى مسار المعالجة (`RouteJournalDraft`)، بينما يترك لمكون القواعد (`internal/rules`) تحديد ما إذا كان الحدث ينتج أثراً (`1` أو `N`) أو لا ينتج أثراً (`0 / NO_IMPACT`) مثل `sales.order.confirmed`.

---

## 4. خارطة خطوات إضافة قطاع المبيعات في `accountant_integration`

لإضافة قطاع المبيعات بصورة سليمة ومؤهلة للإنتاج، يُنفذ المسار الآتي:

1. **تحديد كتالوج أحداث القطاع (`Event Catalog`):** اعتماد الأحداث الستة الأساسية لدورة المبيعات (`order.confirmed`, `delivery.completed`, `invoice.posted`, `credit_note.issued`, `debit_note.issued`, `advance.received`) وتوثيقها في مواصفة رسمية.
2. **التطبيع (`internal/normalization`):**
   - إنشاء وحدة متخصصة `sales_sector.go` وتوظيف المحول المالي القياسي المشترك `normalizeFinancialPayload` لتفادي تكرار المنطق.
   - تسجيل مفاتيح `(sales, <event_type>, 1.0)` في `NewDefaultRegistry()` وتحديث `documentType()` لربط كل حدث بنوع مستنده المرجعي.
3. **التحقق (`internal/validation`):**
   - تسجيل سياسات التحقق للأحداث الستة في `NewValidator()` (مع ضبط `RequireLines: false` لحدث `sales.advance.received` لأن الدفعة المقدمة قد ترد كمبلغ مالي إجمالي دون سطور أصناف تفصيلية، مع الإبقاء على `RequireLines: true` لبقية أحداث المبيعات).
4. **التوجيه (`internal/routing`):**
   - تسجيل الأحداث الستة في `NewSelector()` لتمريرها عبر خط المعالجة المحاسبية (`RouteJournalDraft`).
5. **قواعد `UFIS` والربط المحاسبي (`internal/rules` & `internal/mapping`):**
   - تعريف قواعد الاشتقاق لكل شركة/مستأجر بحيث يعطي `sales.order.confirmed` أثر `NO_IMPACT`، ويعطي `sales.invoice.posted` و`sales.delivery.completed` و`sales.credit_note.issued` و`sales.debit_note.issued` و`sales.advance.received` قيودها المعتمدة من مالك المحاسبة.
6. **تأهيل التكامل وبوابات الجاهزية (`Gate A`–`Gate G`):**
   - إنشاء سجل تأهيل مستقل في `docs/operations/integrations/sales-omnichannel-v1.yaml` واستيفاء اختبارات الوحدة والعقود والتكامل والأمن والـ Pilot قبل الانتقال إلى `APPROVED`.
