-- Template nodes seeded by 0021 and 0024 used data_semantic_type values that are not in the
-- "DataSemanticType" enum: "domain", "json" and "location". The clone validator rejects them,
-- so those templates could not be used. Map them to enum values. Fresh installs get the
-- corrected values from 0021 and 0024 directly; this fixes databases that already ran them.
-- jsonb::text always writes `"key": "value"`, so plain replace() matches every occurrence.
UPDATE public."TableTemplate" SET
  nodes = replace(replace(replace(nodes::text,
    '"data_semantic_type": "domain"', '"data_semantic_type": "companyDomain"'),
    '"data_semantic_type": "json"', '"data_semantic_type": "jsonData"'),
    '"data_semantic_type": "location"', '"data_semantic_type": "region"')::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE nodes::text ~ '"data_semantic_type": "(domain|json|location)"';
