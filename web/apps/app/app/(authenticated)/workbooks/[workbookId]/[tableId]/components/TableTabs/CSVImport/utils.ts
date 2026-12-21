import { Type, Hash, Link, Calendar, Mail, LucideIcon } from "lucide-react";
import { TableColumn } from "@/services/types";
import { FileValidationResult } from "./types";

export const MAX_FILE_SIZE = 10 * 1024 * 1024; // 10MB
export const MAX_CSV_COLUMNS = 100;
export const COLUMN_LIST_HEIGHT = "h-96";

/**
 * Validates if a file is a valid CSV file
 * @param file - The file to validate
 * @returns Object with isValid boolean and error message if invalid
 */
export const validateFile = (file: File): FileValidationResult => {
  const fileName = file.name.toLowerCase();
  const isValidExtension = fileName.endsWith(".csv") || file.type === "text/csv";

  if (!isValidExtension) {
    return { isValid: false, error: "Invalid file type. Please upload a CSV file." };
  }

  if (file.size > MAX_FILE_SIZE) {
    return { isValid: false, error: `File size exceeds ${MAX_FILE_SIZE / (1024 * 1024)}MB limit.` };
  }

  return { isValid: true };
};

/**
 * Gets the appropriate icon for a field type
 * @param type - The field type
 * @returns Lucide icon component
 */
export const getFieldTypeIcon = (type: string): LucideIcon => {
  switch (type?.toLowerCase()) {
    case "text":
      return Type;
    case "number":
    case "currency":
      return Hash;
    case "url":
      return Link;
    case "date":
      return Calendar;
    case "email":
      return Mail;
    default:
      return Type;
  }
};

/**
 * Filters existing columns based on search query
 * @param columns - Array of table columns
 * @param searchQuery - Search query string
 * @returns Filtered array of columns
 */
export const filterColumns = (columns: TableColumn[], searchQuery: string): TableColumn[] => {
  if (!searchQuery) return columns;
  const query = searchQuery.toLowerCase();
  return columns.filter((col) => (col.displayName ?? "").toLowerCase().includes(query));
};
