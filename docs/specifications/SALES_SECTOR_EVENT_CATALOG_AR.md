# كتالوج أحداث ومواصفة قطاع المبيعات (`Sales Sector Event Catalog`)

- **الحالة:** نشط — معتمد تقنياً (`Gate A` عقدياً)
- **القطاع:** `sales` (المبيعات المؤسسية والقنوات المتعددة — `Order-to-Cash`)
- **إصدار العقد:** `1.0`
- **المرجع البحثي:** [SALES_SECTOR_EXPANSION_OFFICIAL_RESEARCH_AR.md](../analysis/SALES_SECTOR_EXPANSION_OFFICIAL_RESEARCH_AR.md)
- **المرجع الحاكم للتأهيل:** [INTEGRATION_PLATFORM_PRODUCTION_READINESS.md](../operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md)

---

## 1. قائمة أحداث قطاع المبيعات المعتمدة

| # | `source_system` | `event_type` | `schema_version` | نوع المستند (`documentType`) | اشتراط السطور (`RequireLines`) | الأثر القياسي في `UFIS` (`0/1/N`) | المرجع المعياري |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `sales` | `sales.order.confirmed` | `1.0` | `sales_order` | `true` | `0` (`NO_IMPACT` افتراضياً) | IFRS 15 (تحديد العقد) |
| 2 | `sales` | `sales.delivery.completed` | `1.0` | `sales_delivery` | `true` | `1` أو `N` (تكلفة مبيعات + مخزون / أو إيراد عند التسليم) | IFRS 15 + IAS 2 |
| 3 | `sales` | `sales.invoice.posted` | `1.0` | `sales_invoice` | `true` | `N` (ذمم/نقدية + إيراد + ضريبة + COGS اختيارياً) | IFRS 15 + UBL 2.1 (`388`) / ZATCA |
| 4 | `sales` | `sales.credit_note.issued` | `1.0` | `sales_credit_note` | `true` | `N` (عكس إيراد/مرتجع + ضريبة + ذمم) | IFRS 15 + UBL 2.1 (`381`) / ZATCA |
| 5 | `sales` | `sales.debit_note.issued` | `1.0` | `sales_debit_note` | `true` | `N` (ذمم + إيراد إضافي + ضريبة) | UBL 2.1 (`383`) / ZATCA |
| 6 | `sales` | `sales.advance.received` | `1.0` | `sales_advance` | `false` | `1` أو `N` (نقدية/بنك + التزام عقد/إيراد مؤجل + ضريبة دفعة) | IFRS 15 + UBL 2.1 (`386`) / ZATCA |

---

## 2. العقد القياسي للحمولة (`Canonical Payload Schema v1.0`)

تشترك جميع أحداث قطاع `sales` في بنية الحمولة المالية الموحدة المتوافقة مع `internal/normalization`:

```json
{
  "document_id": "INV-2026-0001",
  "currency": "SAR",
  "customer_ref": "cust-1042",
  "lines": [
    {
      "line_id": "line-1",
      "item_ref": "sku-100",
      "description": "Enterprise Subscription / Product A",
      "quantity": 2,
      "unit": "each",
      "unit_price": 100.00,
      "net_amount": 200.00,
      "dimensions": {
        "channel": "b2b",
        "region": "riyadh"
      }
    }
  ],
  "taxes": [
    {
      "tax_code": "VAT15",
      "rate": 0.15,
      "amount": 27.00
    }
  ],
  "discounts": [
    {
      "reason": "contract_discount",
      "amount": 20.00
    }
  ],
  "dimensions": {
    "sales_channel": "b2b_portal",
    "cost_center": "cc-sales-01"
  },
  "totals": {
    "subtotal": 200.00,
    "discount": 20.00,
    "tax": 27.00,
    "total": 207.00
  }
}
```

### قواعد التحقق البنيوي والحسابي (`RFC 9457` / `internal/validation`)

- **العملة (`currency`):** رمز `ISO 4217` صالح، وتخضع كل المبالغ لدقة الوحدات الصغرى الخاصة بالعملة.
- **السطور (`lines`):** إلزامية (`RequireLines: true`) في جميع الأحداث باستثناء `sales.advance.received` (`RequireLines: false`) حيث يجوز ورود `lines: []` مع إجمالي الدفعة المقدمة في `totals`.
- **التوازن الحسابي (`ARITHMETIC_INVARIANT`):**
  - لكل سطر: `round(unit_price * quantity, scale) == net_amount`.
  - الإجماليات: `subtotal - discount + tax == total`.
  - مجموع سطور الضرائب = `totals.tax`، ومجموع سطور الخصومات = `totals.discount`.

---

## 3. متطلبات التفعيل الإنتاجي لكل عميل/موصل

لا يُسمح بتمرير أي حركة مبيعات حقيقية قبل:

1. استكمال سجل التأهيل [sales-omnichannel-v1.yaml](../operations/integrations/sales-omnichannel-v1.yaml) وتوقيع المالكين.
2. اعتماد خريطة الحسابات (`Mapping`) والضرائب وقواعد `UFIS` لكل شركة (`tenant_id`, `company_id`, `allowed_ledger_ids`) من مالك المحاسبة (`Accounting Owner`).
