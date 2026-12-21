#!/bin/bash

# Test script for Extract URLs and Emails custom function
# Usage: bash test_extract_urls_emails.sh

BASE_URL="http://localhost:8080/api/v1/custom-functions/extract-urls-emails"

echo "========================================="
echo "Testing Extract URLs and Emails"
echo "========================================="
echo ""

# Test 1: Extract from webpage content
echo "Test 1: Extract from webpage content"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Visit our website at https://example.com or contact us at info@example.com for more information. You can also check out www.sample.org"
  }' | jq '.'
echo -e "\n"

# Test 2: Multiple emails
echo "Test 2: Multiple emails"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Contact: john@company.com, jane@company.com, support@example.org"
  }' | jq '.'
echo -e "\n"

# Test 3: Mixed protocols
echo "Test 3: Mixed protocols"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Resources: http://docs.example.com, https://api.example.com, ftp://files.example.com"
  }' | jq '.'
echo -e "\n"

# Test 4: Duplicates (case insensitive)
echo "Test 4: Duplicates (case insensitive)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Email John@Example.com or john@example.com. Visit Example.com or example.com"
  }' | jq '.'
echo -e "\n"

# Test 5: URLs with paths and query params
echo "Test 5: URLs with paths and query params"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Check https://example.com/path/to/page?id=123&ref=home#section"
  }' | jq '.'
echo -e "\n"

# Test 6: No matches
echo "Test 6: No matches"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "This is just plain text with no URLs or emails."
  }' | jq '.'
echo -e "\n"

# Test 7: URLs without protocol
echo "Test 7: URLs without protocol"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Visit example.com and sample.org for more info"
  }' | jq '.'
echo -e "\n"

# Test 8: Email with plus and dots
echo "Test 8: Email with plus and dots"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Send to john.doe+test@example.com or jane_smith@sample.co.uk"
  }' | jq '.'
echo -e "\n"

# Test 9: Multiple URLs in paragraph
echo "Test 9: Multiple URLs in paragraph"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Check out https://github.com/user/repo, visit www.stackoverflow.com, or browse docs.python.org for tutorials"
  }' | jq '.'
echo -e "\n"

# Test 10: Mixed content with newlines
echo "Test 10: Mixed content with newlines"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Website: https://example.com\\nEmail: contact@example.com\\nSupport: help@support.org"
  }' | jq '.'
echo -e "\n"

# Test 11: URLs with subdomains
echo "Test 11: URLs with subdomains"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Visit api.v2.example.com or docs.internal.company.org"
  }' | jq '.'
echo -e "\n"

# Test 12: Long realistic text (scraped content simulation)
echo "Test 12: Long realistic text (scraped content)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Welcome to our website! For more information, visit https://www.example.com or email us at info@example.com. Our support team can be reached at support@example.com. Check our API documentation at https://api.example.com/docs and developer portal at dev.example.com. Follow us on social media or contact sales@example.com for business inquiries."
  }' | jq '.'
echo -e "\n"

# Test 13: URLs with ports
echo "Test 13: URLs with ports"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Local development at localhost:3000 or staging at staging.example.com:8080"
  }' | jq '.'
echo -e "\n"

# Test 14: Email addresses in different formats
echo "Test 14: Email addresses in different formats"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Contact: user@domain.com, admin@sub.domain.org, info@company.co.uk"
  }' | jq '.'
echo -e "\n"

# Test 15: Error case - Empty text (should return error)
echo "Test 15: Error case - Empty text (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": ""
  }' | jq '.'
echo -e "\n"

# Test 16: Error case - Whitespace only (should return error)
echo "Test 16: Error case - Whitespace only (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "     "
  }' | jq '.'
echo -e "\n"

# Test 17: Text with HTML tags
echo "Test 17: Text with HTML tags"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "<a href=\"https://example.com\">Click here</a> or email <a href=\"mailto:info@example.com\">us</a>"
  }' | jq '.'
echo -e "\n"

# Test 18: GitHub URLs
echo "Test 18: GitHub URLs"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Check the repo at https://github.com/user/project and clone from git@github.com:user/repo.git"
  }' | jq '.'
echo -e "\n"

# Test 19: Multiple TLDs
echo "Test 19: Multiple TLDs"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Visit site.com, site.net, site.org, site.io, site.ai, site.dev"
  }' | jq '.'
echo -e "\n"

# Test 20: Edge case - URL-like but invalid
echo "Test 20: Edge case - URL-like patterns"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Version 1.2.3 released. File saved as document.pdf at 192.168.1.1"
  }' | jq '.'
echo -e "\n"

# Test 21: Security - JavaScript URLs (should be filtered)
echo "Test 21: Security - JavaScript URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Click here: javascript:alert(\"XSS\") or visit example.com"
  }' | jq '.'
echo -e "\n"

# Test 22: Security - Data URLs (should be filtered)
echo "Test 22: Security - Data URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Image: data:text/html,<script>alert(\"XSS\")</script> and https://safe.com"
  }' | jq '.'
echo -e "\n"

# Test 23: Security - Script injection in URL (should be filtered)
echo "Test 23: Security - Script injection in URL (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Visit example.com/page?param=<script>alert(1)</script> or normal.com"
  }' | jq '.'
echo -e "\n"

# Test 24: Security - Event handlers in URL (should be filtered)
echo "Test 24: Security - Event handlers in URL (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Link: example.com/page?onerror=alert(1) or safe-site.org"
  }' | jq '.'
echo -e "\n"

# Test 25: Security - Localhost URLs (should be filtered)
echo "Test 25: Security - Localhost URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Dev server: http://localhost:3000 and production: https://example.com"
  }' | jq '.'
echo -e "\n"

# Test 26: Security - IP address URLs (should be filtered)
echo "Test 26: Security - IP address URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Suspicious: http://192.168.1.1/phishing and legit: example.com"
  }' | jq '.'
echo -e "\n"

# Test 27: Security - File protocol (should be filtered)
echo "Test 27: Security - File protocol (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Local file: file:///etc/passwd and website: https://example.com"
  }' | jq '.'
echo -e "\n"

# Test 28: Security - Encoded script tags (should be filtered)
echo "Test 28: Security - Encoded script tags (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Encoded: example.com%3cscript%3ealert(1)%3c/script%3e and safe.com"
  }' | jq '.'
echo -e "\n"

# Test 29: Security - Punycode domains (should be filtered)
echo "Test 29: Security - Punycode/IDN domains (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Suspicious: xn--exmple-cua.com and normal: example.com"
  }' | jq '.'
echo -e "\n"

# Test 30: Security - Double encoded URLs (should be filtered)
echo "Test 30: Security - Double encoded URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Obfuscated: example.com%25252Fmalicious and clean: test.org"
  }' | jq '.'
echo -e "\n"

# Test 31: Security - Mixed malicious and safe content
echo "Test 31: Security - Mixed malicious and safe content"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Contact support@example.com, visit https://docs.example.com, but avoid javascript:void(0) and http://127.0.0.1"
  }' | jq '.'
echo -e "\n"

# Test 32: Security - VBScript URLs (should be filtered)
echo "Test 32: Security - VBScript URLs (should be filtered)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Old attack: vbscript:msgbox(\"XSS\") and modern: https://secure.com"
  }' | jq '.'
echo -e "\n"

echo "========================================="
echo "All tests completed!"
echo "========================================="
