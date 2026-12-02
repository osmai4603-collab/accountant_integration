# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.6` والقسم `3`)
- **المكون المستهدف:** مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون الهوية والتوجيه والربط بالاعتماد على المعايير والمصادر الهندسية الرسمية الموثوقة (OWASP API Security Top 10 — API1:2023 BOLA، NIST SP 800-207 Zero Trust Architecture، Microsoft Azure Architecture Center — Multitenant Identity & Tenant Mapping، Enterprise Integration Patterns — Content-Based Router & Routing Slip & Content Enricher، DAMA-DMBOK Crosswalk / Cross-Reference، ISO 8000 Master Data Quality، Martin Fowler Temporal Patterns — Effectivity / Temporal Property / Bitemporal History، W3C PROV-DM).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L97-L108) ومصفوفة الحدود (§3) وبين المعايير والمصادر الهندسية والأمنية الرسمية أن **المواصفة المحلية تتسق بدقة مع الأنماط القياسية في أمن الأنظمة متعددة المستأجرين، وتوجيه الرسائل، وإدارة البيانات المرجعية المؤرخة**، وذلك في المحاور الآتية:

1. **عدم الثقة بمعرفات السياق القادمة من الحمولة وحل الهوية من مصدر موثوق:** اشتراط حل هوية المستأجر والشركة والدفتر من إعدادات ربط موثوقة ومصرح بها، وحظر قبولها من حمولة المصدر دون تحقق، يتطابق مباشرة مع ضوابط منع ثغرة **تجاوز التفويض على مستوى الكائن (`OWASP API1:2023 — BOLA`)** ومبادئ **معمارية الثقة الصفرية (`NIST SP 800-207`)** وإرشادات **تعيين الطلبات للمستأجرين في `Azure Architecture Center`**.
2. **الربط المرجعي والإثراء الدلالي دون اختلاق كيانات أو سياسات:** ترجمة معرفات الأنظمة الخارجية (الأصناف، الفروع، الأطراف، الأبعاد) إلى الكيانات والأبعاد المعتمدة في المنصة يطابق نمط **مُثري المحتوى (`Content Enricher`)** في *Enterprise Integration Patterns*، ومفهوم **جداول العبور والربط (`Crosswalk / Cross-Reference Tables`)** في **DAMA-DMBOK**، ومعايير قابلية النقل والمنشأ في **ISO 8000**.
3. **تطبيق الخرائط المؤرخة بإصداراتها وتثبيت النسخة لأغراض التكرار والتدقيق:** تقييد تطبيق الخرائط بإصداراتها وتواريخ سريانها وتثبيت نسخة الخريطة المستخدمة مع كل عملية معالجة يستند إلى أنماط الزمن عند مارتن فاولر (**`Effectivity`** و**`Temporal Property`** و**`Bitemporal History`**) ونموذج تتبع الأنساب **`W3C PROV-DM`**.
4. **اختيار مسار المعالجة التشغيلي دون تسريب منطق المحاسبة:** اختيار مسار المعالجة المناسب لنوع الحدث والقطاع يتوافق مع نمطي **الموجّه القائم على المحتوى (`Content-Based Router`)** و**بطاقة التوجيه (`Routing Slip`)** في EIP، مع إبقاء تحديد السياسات والقيود المحاسبية حكراً على المحرك المحاسبي.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.6 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| حل هوية المستأجر والشركة والدفتر من إعدادات ربط موثوقة ومصرح بها | Server-Side Context Resolution & Explicit Authorization Binding | Microsoft Azure Architecture Center (Multitenancy) / NIST SP 800-207 |
| التحقق من أهلية المصدر للعمل على الشركة/الدفتر ومنع قبول معرفات الحمولة دون تحقق | Prevention of Broken Object Level Authorization (BOLA) & Cross-Tenant Isolation | OWASP API Security Top 10 (API1:2023) |
| اختيار مسار المعالجة المناسب لنوع الحدث والقطاع | Content-Based Router / Routing Slip | Enterprise Integration Patterns (EIP) |
| ترجمة معرفات الأصناف والفروع والأطراف والأبعاد إلى كيانات المنصة المعتمدة | Content Enricher + Master Data Crosswalk / Cross-Reference (`XREF`) | EIP / DAMA-DMBOK / ISO 8000 |
| تطبيق خرائط المعرفات والأبعاد بإصداراتها وتواريخ سريانها | Effectivity / Temporal Property / Valid-Time Mapping | Martin Fowler Temporal Patterns |
| تثبيت نسخة الخريطة المستخدمة مع كل عملية معالجة لضمان قابلية التكرار والتدقيق | Bitemporal Auditability & Provenance Pinning (`used` / `wasDerivedFrom`) | Martin Fowler (Bitemporal) / W3C PROV-DM |
| حظر إنشاء سياسات محاسبية أو قيود بديلة عن المحرك | Strict Separation of Routing/Mapping vs. Domain Policy Execution (ACL Boundary) | DDD Bounded Context / EIP |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

يقع مكون **الهوية والتوجيه والربط (`Identity, Routing & Mapping`)** في موضع حرج بين **التطبيع والتحقق (§2.4–§2.5)** وبين **بوابة المحرك (§2.8)**، ويقوده مكون **تنسيق دورة الحياة (§2.7)**:

- **الفرق الجوهري عن التطبيع (`Normalization — §2.4`):** التطبيع يترجم *البنية واللغة القطاعية* للحدث إلى النموذج الاقتصادي الموحد (معرفات المصدر تبقى كما هي بصفتها معرفات خارجية). أما مكون الهوية والتوجيه والربط فيحل *السياق المؤسسي المعتمد* (`tenant_id`, `company_id`, `ledger_id`) ويربط تلك المعرفات الخارجية بكيانات المنصة المعتمدة (`canonical_item_id`, `canonical_branch_id`, `canonical_party_id`, `dimensions`).
- **الفرق الجوهري عن بوابة المحرك (`Engine Gateway — §2.8`) والمحرك المحاسبي:** لا يحدد هذا المكون شجرة الحسابات المحاسبية ولا القواعد المحاسبية للترحيل ولا ينشئ قيوداً بديلة؛ بل يزوّد الحدث الموحد بالسياق المؤسسي المعتمد والمعرفات والأبعاد المربوطة ومسار المعالجة التشغيلي، لتتولى بوابة المحرك تسليمه إلى المحرك المحاسبي.

---

## 3. حل السياق المؤسسي والتحقق من الأهلية (`Identity Resolution & Tenant/Ledger Authorization`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الأولى والحدود السياقية:

- *«1. حل هوية المستأجر والشركة والدفتر من إعدادات ربط موثوقة ومصرح بها.»*
- *«داخل النطاق: التحقق من أهلية المصدر للعمل على الشركة/الدفتر.»*
- *«خارج النطاق: قبول معرفات الشركة أو الدفتر من حمولة المصدر دون تحقق.»*

### 3.1 مخاطر الثقة بمعرفات الحمولة (`OWASP API1:2023 — BOLA`)

يصنف معيار **OWASP API Security Top 10 (إصدار 2023)** ثغرة **Broken Object Level Authorization (API1:2023 — BOLA)** بوصفها الخطر الأول والأكثر شيوعاً في واجهات البرمجة والأنظمة متعددة المستأجرين:

- **جوهر الثغرة:** تقع الثغرة عندما يقبل النظام معرفات مثل `tenant_id` أو `company_id` أو `ledger_id` من جسم الرسالة (`payload`) أو الترويسات غير الموثقة، ويكتفي بالتحقق من *مصادقة* المتصل (`Authentication`) دون التحقق من *أهليته وتفويضه* (`Authorization`) للعمل على ذلك المستأجر أو الشركة أو الدفتر بعينه.
- **الأثر في التكامل المحاسبي:** إذا قبلت طبقة التكامل `company_id` من حمولة نظام نقاط بيع خارجي دون ربط موثق، فقد يتمكن مصدر مخترق أو مضبوط بالخطأ من حقن أحداث مالية في دفاتر شركة أخرى أو مستأجر آخر (**Cross-Tenant Data Injection**).
- **الضابط القياسي:** يوصي OWASP بالاعتماد على **سياق الهوية المثبت على جانب الخادم (`Server-Side Verified Context`)** وربطه صراحةً بقواعد الملكية والتفويض، وعدم تمرير أي معرف كائن أو مستأجر من المدخلات دون التحقق من أهلية المصدر تجاهه.

### 3.2 الثقة الصفرية وعزل المستأجرين (`NIST SP 800-207` & `Azure Architecture Center`)

1. **معمارية الثقة الصفرية (`NIST SP 800-207`):** ينص المبدأ الأساسي في منشور **NIST SP 800-207** على عدم منح أي ثقة ضمنية بناءً على مصدر الشبكة أو قناة الاتصال وحدها، وإلزامية تقييم التفويض لكل طلب عبر **محرك السياسات (`Policy Engine`)** بالاستناد إلى هوية المصدر الموثقة والبيانات المرجعية المعتمدة.
2. **تعيين الطلبات للمستأجرين (`Azure Architecture Center — Map Requests to Tenants`):**
   - يميز *Azure Architecture Center* بين طرق تعيين السياق في الأنظمة متعددة المستأجرين، ويؤكد أن ربط الطلب بالمستأجر يجب أن يتم عبر **مطالبات موقّعة (`Verified Identity Claims`)** أو **جداول ربط موثوقة في طبقة التحكم (`Control-Plane Tenant Directory / Binding Store`)**.
   - **إسقاط مباشر على `accountant_integration`:**
     - يتسلم المكون هوية القناة/الموصل الموثقة من سياق الاستيعاب (`authenticated_source_id` / `connector_id`).
     - يستعلم من إعدادات الربط الموثوقة عن نطاق الشركات والدفاتر المخوّل لهذا المصدر بالعمل عليها.
     - إذا وردت إشارة شركة أو فرع خارجي في الحمولة، تُستخدم فقط كـ *مفتاح ترشيح* ضمن نطاق الشركات المسموح بها للمصدر؛ وإذا تعارضت أو لم يكن المصدر مؤهلاً، يُرفض الحدث صراحةً (`UNAUTHORIZED_COMPANY_OR_LEDGER_BINDING`) ولا يُقبل أبداً معرف غير موثق.

---

## 4. اختيار مسار المعالجة (`Processing Path Routing`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الرابعة: *«4. اختيار مسار المعالجة المناسب لنوع الحدث والقطاع»* وفي النطاق: *«اختيار مسار المعالجة»*.

### 4.1 نمط الموجّه القائم على المحتوى (`Content-Based Router`) — EIP

في مرجع *Enterprise Integration Patterns (EIP)*:

- **الوظيفة:** يفحص **الموجّه القائم على المحتوى (`Content-Based Router`)** خصائص الرسالة الموحدة (مثل `sector`، `canonical_event_type`، `tenant_tier`، أو طبيعة المستند الاقتصادي) ويوجّهها إلى قناة أو مسار المعالجة المخصص لها **دون تعديل المحتوى الاقتصادي للرسالة**.
- **الاستخدام في طبقة التكامل:** يحدد المكون المسار التشغيلي المطلوب لنوع الحدث والقطاع (مثل: مسار الفوترة الفورية لقطاع التجزئة، مسار التسويات المجمّعة لقطاع التجارة الإلكترونية، أو مسار إشعارات الدائن والضرائب)، دون أن يتضمن قواعد ترحيل محاسبية.

### 4.2 نمط بطاقة التوجيه (`Routing Slip`) — EIP

عندما يختلف تسلسل خطوات المعالجة اللاحقة حسب القطاع أو نوع الحدث (مثلاً: هل يتطلب الحدث التحقق من أبعاد مراكز التكلفة، أو مطابقة ضريبية إضافية قبل تسليمه لبوابة المحرك؟):

- يوصي نمط **`Routing Slip`** في EIP بإرفاق **قائمة خطوات المسار المعتمدة (`Processing Route / Itinerary`)** ببيانات سياق الحدث الموحد.
- يمكّن ذلك مكون **تنسيق دورة الحياة (`Lifecycle Orchestration — §2.7`)** من قيادة التنفيذ عبر الخطوات المحددة دون تضمين شروط قطاعية متشعبة داخل المنسق نفسه.

---

## 5. ربط المعرفات والأبعاد بالكيانات المعتمدة (`Cross-Reference Mapping & Master Data`)

تغطي المواصفة المحلية هذا المحور في المسؤولية الجوهرية والنطاق: *«ربط معرفات النظام الخارجي بالكيانات والأبعاد المعتمدة للمنصة»* و*«ترجمة معرفات الأصناف والفروع والأطراف والأبعاد»*.

### 5.1 نمط مُثري المحتوى (`Content Enricher`) — EIP

في *Enterprise Integration Patterns*:

- يرسل النظام القطاعي معرفاته المحلية فقط (مثل `ext_item_sku = "SKU-901"` أو `ext_branch = "BR-RYD-01"` أو `ext_customer = "CUST-44"`).
- يقوم مكون الهوية والتوجيه والربط بدور **`Content Enricher`**: يستعلم من مخزن الخرائط المعتمد لإثراء الحدث الاقتصادي الموحد بالمعرفات المعيارية للمنصة (`canonical_item_id`، `canonical_branch_id`، `canonical_party_id`، و`dimension_bindings`) مع إبقاء المعرفات الخارجية الأصلية محفوظة لأغراض المراجعة والتتبع.

### 5.2 جداول العبور والربط المرجعي (`DAMA-DMBOK Crosswalk / XREF`) ومعيار `ISO 8000`

1. **إدارة البيانات المرجعية والرئيسية (`DAMA-DMBOK — Chapter 10`):**
   - يعرّف دليل **DAMA-DMBOK** جداول **`Crosswalk / Cross-Reference (XREF)`** بأنها الآلية القياسية لترجمة المفاتيح والرموز بين الأنظمة المغذية (`Feeder Systems`) وبين السجل الذهبي الموحد للمنصة (`Golden Record / Master Hub`).
   - يشترط DAMA-DMBOK وجود **حوكمة صريحة (`Data Stewardship`)** وضبط لإصدارات جداول الربط، ومنع التعديل العشوائي للمفاتيح المرجعية.
2. **جودة البيانات الرئيسية وقابلية التحقق (`ISO 8000-100 / 8000-110 / 8000-115`):**
   - يشدد معيار **ISO 8000** على **عدم الغموض الدلالي (`Semantic Unambiguity`)** و**تتبع المنشأ (`Provenance`)** عند تبادل معرفات البيانات الرئيسية (الأصناف، الأطراف، الوحدات التنظيمية).
   - بناءً عليه، يجب أن يكون كل ربط بين `(source_system, external_entity_type, external_id)` وبين الكيان المعتمد في المنصة **أحادياً وحتمياً ضمن نطاق الشركة والتاريخ الساري**؛ وفي حال غياب الربط أو تعدد المطابقات الغامضة، يجب **التوقف الصريح (`Fail-Fast`)** وإبلاغ مكون التنسيق (`UNMAPPED_ENTITY_IDENTIFIER` أو `AMBIGUOUS_MAPPING`) بدلاً من التخمين أو إنشاء كيانات وهمية.

---

## 6. التأريخ والإصدارات وقابلية التكرار والتدقيق (`Effective-Dated Versioning & Auditability`)

تغطي المواصفة المحلية هذا المحور في الوظيفتين الثانية والثالثة:

- *«2. تطبيق خرائط المعرفات والأبعاد بإصداراتها وتواريخ سريانها.»*
- *«3. تثبيت نسخة الخريطة المستخدمة مع كل عملية معالجة لضمان قابلية التكرار والتدقيق.»*

### 6.1 أنماط الزمن: السريان (`Effectivity`) والخاصية الزمنية (`Temporal Property`) — Martin Fowler

في توثيق مارتن فاولر لأنماط الزمن (*Temporal Patterns*):

1. **نمط السريان (`Effectivity`):**
   - لا تكون الخرائط التنظيمية (مثل ارتباط فرع بمركز تكلفة، أو ارتباط صنف خارجي بفئة منصة) ثابتة إلى الأبد؛ بل تتغير عبر الزمن (إعادة هيكلة فروع، دمج أصناف، تغيير أبعاد).
   - يضيف نمط `Effectivity` نطاقاً زمنياً صريحاً (`effective_from`, `effective_to`) لكل قاعدة ربط، بحيث يُحل المعرف وفق **تاريخ السريان الاقتصادي للحدث (`effective_at`)** المحدد في غلاف العقد الموحد (§2.3)، وليس بالضرورة وقت وصول الرسالة أو وقت تشغيل العامل.
   - يمكن صياغة قاعدة الحل الحتمي للخريطة بالشرط الآتي:
     $$\text{ActiveMapping}(k, t_{\text{eff}}) = \{ m \in \text{Mappings} \mid m.\text{key} = k \;\land\; m.\text{effective\_from} \le t_{\text{eff}} < m.\text{effective\_to} \}$$
2. **نمط التاريخ ثنائي البعد (`Bitemporal History`):**
   - يميز فاولر بين بعدين مستقلين للزمن:
     - **زمن السريان الفعلي (`Valid Time / Effective Time`):** متى كان الربط صحيحاً في الواقع التشغيلي.
     - **زمن السجل (`Transaction / Record Time`):** متى أُنشئ أو عُدّل إصدار الخريطة في النظام.
   - تتيح البنية ثنائية البعد (أو الإصدارات غير القابلة للتعديل `Immutable Versioned Mappings`) الإجابة بدقة تدقيقية عن سؤالين مختلفين: *ما هو الربط الذي كان سارياً في تاريخ العملية؟* و*ما هي نسخة الخريطة التي اعتمدها النظام فعلياً لحظة معالجة الحدث؟*

### 6.2 تثبيت نسخة الخريطة وقابلية التكرار (`Mapping Pinning & W3C PROV-DM`)

- **لماذا لا يكفي الرجوع إلى تاريخ السريان وحده؟** إذا أُعيد تصحيح خريطة بأثر رجعي بعد معالجة الحدث (إدخال إصدار جديد لنفس الفترة الزمنية)، فإن إعادة تشغيل الحدث لاحقاً دون تثبيت النسخة ستُنتج نتيجة مختلفة عن النتيجة الأصلية.
- **الربط مع معيار `W3C PROV-DM`:** يفرض نموذج الأنساب **W3C PROV-DM** توثيق الكيانات المرجعية المستخدمة (`used`) في كل نشاط اشتقاق (`Activity`). بتثبيت `(mapping_set_id, mapping_version, resolved_at)` داخل سجل المعالجة ومخرجات الربط:
  1. يملك المدقق المالي والتقني دليلاً قطعياً على سبب ترجمة المعرف الخارجي إلى الكيان المعتمد في لحظة المعالجة.
  2. يمكن لآلية إعادة التشغيل (`Replay`) الاختيار الواعي بين **إعادة التشغيل الحتمي بنفس نسخة الخريطة المثبتة** (للتحقق والتدقيق) أو **إعادة التشغيل المصرح بها بإصدار خريطة مصحح** (عند معالجة أخطاء الربط).

---

## 7. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمصادر الرسمية، يُحظر على مكون الهوية والتوجيه والربط الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **قبول `tenant_id` أو `company_id` أو `ledger_id` من حمولة المصدر دون تحقق** | يفتح ثغرة **BOLA (`OWASP API1:2023`)** ويكسر عزل المستأجرين ومبدأ الثقة الصفرية (`NIST SP 800-207`) | هذا المكون يتحقق عبر إعدادات ربط موثوقة ومصرح بها فقط |
| **تعديل الخرائط القائمة بأثر رجعي دون إصدار جديد** | يدمّر قابلية التكرار والتدقيق ويكسر سجل الأنساب (`Bitemporal History` / `W3C PROV-DM`) | إنشاء إصدار جديد مؤرخ وتثبيت النسخة المستخدمة في كل معالجة |
| **تجاهل المعرفات غير المربوطة أو تخمينها أو اختلاق كيانات** | يخرق متطلبات الدقة وعدم الغموض الدلالي (`ISO 8000`) ويؤدي إلى قيود على كيانات خاطئة | الفشل الصريح (`Fail-Fast`) وإبلاغ مكون التنسيق لتعليق/عزل الحدث |
| **إنشاء سياسات محاسبية أو تحديد حسابات القيود البديلة** | يتجاوز حدود السياق المحدود لطبقة التكامل ويزاحم المحرك المحاسبي | المحرك المحاسبي عبر بوابة المحرك (`Engine Gateway`) |
| **تعديل الحمولة الخام الأصلية أو تنفيذ التطبيع القطاعي** | يخلط الترجمة الدلالية بالربط المؤسسي ويفقد المرجع الأصلي للتدقيق | الاستيعاب (`Ingestion`) والتطبيع (`Normalization`) |

---

## 8. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **فصل حسم السياق المؤسسي عن الحمولة الواردة:** تصميم خطوة `ResolveInstitutionalContext` بحيث تعتمد على `authenticated_source_id` وإعدادات الربط المصرح بها في طبقة التحكم، وترفض أي تضارب أو عدم أهلية للشركة أو الدفتر فوراً (`UnauthorizedBinding`).
2. **نمذجة خرائط العبور (`Crosswalk`) ككيانات مؤرخة ومُصدّرة (`Immutable Versioned & Effective-Dated`):** تزويد كل قاعدة ربط بالحقول `(source_system, entity_type, external_id, company_id, canonical_entity_id, version, effective_from, effective_to)`، وحظر التعديل الموضعي (`In-Place Update`) على الإصدارات المعتمدة.
3. **إلزامية تثبيت بصمة الخريطة (`Mapping Snapshot Pinning`):** تضمين قائمة معرفات وإصدارات الخرائط المطبقة (`applied_mapping_versions`) في سجل تتبع الحدث وفي الحدث الموحد المربوط المسلّم لبوابة المحرك.
4. **إرجاع أخطاء ربط وتوجيه مصنفة وقابلة للتشخيص:** التمييز الصريح بين `UNAUTHORIZED_SOURCE_BINDING`، و`UNSUPPORTED_ROUTING_PATH`، و`UNMAPPED_ENTITY_IDENTIFIER` (مع ذكر نوع الكيان والمعرف الخارجي وتاريخ السريان المطلوب) لتمكين المشغّل من معالجة النقص وإعادة التشغيل بأمان.

---

## 9. المصادر الرسمية والموثوقة

1. **OWASP Foundation — OWASP API Security Top 10 (2023):**
   - API1:2023 Broken Object Level Authorization (BOLA): <https://owasp.org/API-Security/editions/2023/en/0xa1-broken-object-level-authorization/>
2. **National Institute of Standards and Technology (NIST):**
   - NIST Special Publication 800-207 — Zero Trust Architecture: <https://csrc.nist.gov/pubs/sp/800/207/final>
3. **Microsoft Learn — Azure Architecture Center (Multitenancy):**
   - Architectural Considerations for Identity in a Multitenant Solution: <https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/identity>
   - Map Requests to Tenants in a Multitenant Solution: <https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/map-requests>
4. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Content-Based Router: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/ContentBasedRouter.html>
   - Routing Slip: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/RoutingSlip.html>
   - Content Enricher: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/ContentEnricher.html>
5. **Martin Fowler — Temporal Patterns:**
   - Effectivity: <https://martinfowler.com/eaaDev/Effectivity.html>
   - Temporal Property: <https://martinfowler.com/eaaDev/TemporalProperty.html>
   - Bitemporal History: <https://martinfowler.com/articles/bitemporal-history.html>
6. **International Organization for Standardization (ISO) & DAMA International:**
   - ISO 8000 (Data Quality & Master Data Standards Overview): <https://www.iso.org/standard/50798.html>
   - DAMA International — Data Management Body of Knowledge (DAMA-DMBOK — Reference & Master Data Management): <https://www.dama.org/cpages/body-of-knowledge>
7. **World Wide Web Consortium (W3C):**
   - W3C PROV-DM (The PROV Data Model — Provenance & `used` / `wasDerivedFrom`): <https://www.w3.org/TR/prov-dm/>
