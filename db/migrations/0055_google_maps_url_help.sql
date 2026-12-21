-- Explain the Google Maps URL format on the RichAPI Google Maps action's url input.
-- Idempotent: re-running sets the same text.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'url' THEN jsonb_set(p, '{description}', to_jsonb('Google Maps search URL that includes the map position, for example https://www.google.com/maps/search/coffee/@40.71,-74.00,14z'::text))
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE id = '019df709-1812-75c8-8d01-a05c31bed803'
  AND jsonb_typeof("inputParameterSchema") = 'array';
