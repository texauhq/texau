#!/usr/bin/env python3
"""
Generate embeddings for FormulaExample records using OpenAI API.
This script fetches all formula examples without embeddings and generates them.
"""

import os
import sys
import psycopg2
from psycopg2.extras import RealDictCursor
from openai import OpenAI
from typing import List
import time

# Configuration
DB_HOST = os.getenv("DB_HOST", "localhost")
DB_PORT = os.getenv("DB_PORT", "5432")
DB_NAME = os.getenv("DB_NAME", "texaudb")
DB_USER = os.getenv("DB_USER", "postgres")
DB_PASSWORD = os.getenv("DB_PASSWORD", "password")
OPENAI_API_KEY = os.getenv("OPENAI_API_KEY", "")

if not OPENAI_API_KEY:
    print("ERROR: OPENAI_API_KEY environment variable not set")
    sys.exit(1)

# Initialize OpenAI client
client = OpenAI(api_key=OPENAI_API_KEY)

def connect_db():
    """Connect to PostgreSQL database"""
    try:
        conn = psycopg2.connect(
            host=DB_HOST,
            port=DB_PORT,
            database=DB_NAME,
            user=DB_USER,
            password=DB_PASSWORD
        )
        return conn
    except Exception as e:
        print(f"ERROR: Failed to connect to database: {e}")
        sys.exit(1)

def get_examples_without_embeddings(conn) -> List[dict]:
    """Fetch all formula examples that don't have embeddings"""
    with conn.cursor(cursor_factory=RealDictCursor) as cur:
        cur.execute('''
            SELECT id, prompt, formula, explanation
            FROM "FormulaExample"
            WHERE embedding IS NULL
            ORDER BY created_at
        ''')
        return cur.fetchall()

def generate_embedding(text: str) -> List[float]:
    """Generate embedding for text using OpenAI API"""
    try:
        response = client.embeddings.create(
            model="text-embedding-ada-002",
            input=text
        )
        return response.data[0].embedding
    except Exception as e:
        print(f"ERROR: Failed to generate embedding: {e}")
        return None

def update_embedding(conn, example_id: str, embedding: List[float]):
    """Update formula example with generated embedding"""
    with conn.cursor() as cur:
        # Convert embedding to pgvector format
        embedding_str = '[' + ','.join(map(str, embedding)) + ']'
        cur.execute('''
            UPDATE "FormulaExample"
            SET embedding = %s::vector
            WHERE id = %s
        ''', (embedding_str, example_id))
    conn.commit()

def main():
    print("Formula Example Embedding Generator")
    print("=" * 50)
    
    # Connect to database
    print(f"Connecting to database: {DB_NAME}...")
    conn = connect_db()
    print("✓ Connected")
    
    # Get examples without embeddings
    print("\nFetching examples without embeddings...")
    examples = get_examples_without_embeddings(conn)
    print(f"✓ Found {len(examples)} examples to process")
    
    if len(examples) == 0:
        print("\nAll examples already have embeddings!")
        conn.close()
        return
    
    # Generate embeddings
    print("\nGenerating embeddings...")
    success_count = 0
    error_count = 0
    
    for i, example in enumerate(examples, 1):
        example_id = example['id']
        prompt = example['prompt']
        
        print(f"[{i}/{len(examples)}] Processing: {prompt[:60]}...")
        
        # Generate embedding for the prompt (not the formula)
        embedding = generate_embedding(prompt)
        
        if embedding:
            update_embedding(conn, example_id, embedding)
            success_count += 1
            print(f"  ✓ Generated embedding (dimension: {len(embedding)})")
        else:
            error_count += 1
            print(f"  ✗ Failed to generate embedding")
        
        # Rate limiting - OpenAI allows 3000 RPM for embeddings
        if i < len(examples):
            time.sleep(0.1)  # Small delay to avoid rate limits
    
    # Summary
    print("\n" + "=" * 50)
    print(f"Embedding Generation Complete!")
    print(f"✓ Success: {success_count}")
    print(f"✗ Errors: {error_count}")
    print("=" * 50)
    
    conn.close()

if __name__ == "__main__":
    main()
