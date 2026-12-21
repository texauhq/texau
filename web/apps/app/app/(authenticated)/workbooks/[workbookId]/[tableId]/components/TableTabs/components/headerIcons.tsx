import { AssetIcon } from '@/components/AssetIcon';
import React from 'react';
import type { TableColumn } from '@/services/types';
import {
  AtSign,
  ArrowDownFromLine,
  Braces,
  Building,
  Calendar,
  CheckCircle,
  CloudDownload,
  FileText,
  Hash,
  HelpCircle,
  Link2,
  Mail,
  MoveUpRight,
  Phone,
  CornerLeftDown,
  Sigma,
  Type,
  Webhook,
} from 'lucide-react';

export interface HeaderIconInfo {
  icon: React.ReactNode;
  title: string;
}

/**
 * Get appropriate icon for text columns based on dataSemanticType
 * (extracted from columnsWithModal.tsx to share between headers)
 */
export const getIconForTextColumn = (column: TableColumn) => {
  const semanticType = column.dataSemanticType?.toLowerCase();

  if (!semanticType) {
    // No semantic type (CSV imports, static columns): guess from the column name.
    const name = (column.displayName || column.name || '').toLowerCase();
    if (/e-?mail/.test(name)) return <Mail size={16} />;
    if (/linkedin|url|website|domain|link/.test(name)) return <Link2 size={16} />;
    if (/phone|mobile/.test(name)) return <Phone size={16} />;
    if (/date|_at$|time/.test(name)) return <Calendar size={16} />;
    if (/company|organi[sz]ation/.test(name)) return <Building size={16} />;
    return <Type size={16} />;
  }

  // Email types
  if (['email', 'workemail', 'personalemail'].includes(semanticType)) {
    return <Mail size={16} />;
  }

  // Phone types
  if (['phone', 'mobilephone', 'workphone', 'officephone', 'homephone'].includes(semanticType)) {
    return <Phone size={16} />;
  }

  // LinkedIn
  if (semanticType === 'linkedinprofileurl') {
    return <Link2 size={16} />;
  }

  // Company identifiers
  if (
    [
      'companyname',
      'companydomain',
      'companywebsite',
      'companylinkedinurl',
    ].includes(semanticType)
  ) {
    return <Building size={16} />;
  }

  // Company descriptions
  if (['companydescription', 'companytagline'].includes(semanticType)) {
    return <FileText size={16} />;
  }

  // Default for unknown semantic types
  return <Type size={16} />;
};

/**
 * Icon component that handles image loading with fallback
 */
const ColumnIconImage: React.FC<{ src: string; alt: string; fallbackIcon: React.ReactNode }> = ({
  src,
  alt,
  fallbackIcon,
}) => (
  <AssetIcon
    src={src}
    alt={alt}
    className="size-4 object-contain"
    fallback={fallbackIcon}
  />
);

/**
 * Shared header icon logic for both AG Grid and legacy React Table headers.
 */
export const getHeaderIconInfoForColumn = (column: TableColumn): HeaderIconInfo => {
  // IconUrl takes highest priority - show provider/action icon if available
  const resolvedIconUrl = column.iconUrl || column.action?.iconUrl || null;
  if (resolvedIconUrl) {
    // Get fallback icon based on column type
    const columnType = column.columnType || column.type;
    let fallbackIcon: React.ReactNode = <HelpCircle size={16} />;
    
    if (columnType === 'processor') {
      fallbackIcon = <CornerLeftDown size={16} />;
    } else if (column.webhookConfigId) {
      fallbackIcon = <Webhook size={16} />;
    }

    return {
      icon: (
        <ColumnIconImage
          src={resolvedIconUrl}
          alt={column.displayName || column.name}
          fallbackIcon={fallbackIcon}
        />
      ),
      title: column.displayName || column.name,
    };
  }

  // Webhook columns take priority
  if (column.webhookConfigId) {
    return { icon: <Webhook size={16} />, title: 'Webhook' };
  }

  const columnType = column.columnType || column.type;

  // Derived columns that belong to a waterfall group
  if (columnType === 'derived' && column.waterfallGroup?.id) {
    return { icon: <ArrowDownFromLine size={16} />, title: 'Waterfall' };
  }

  // Derived columns (formula/calculated columns)
  if (columnType === 'derived') {
    return { icon: <Sigma size={16} />, title: 'Derived' };
  }

  // Data source columns
  if (columnType === 'datasource') {
    return { icon: <CloudDownload size={16} />, title: 'Data Source' };
  }

  if (columnType === 'out') {
    return { icon: <MoveUpRight size={16} />, title: 'Out' };
  }

  if (columnType === 'processor') {
    return { icon: <CornerLeftDown size={16} />, title: 'Processor' };
  }

  if (columnType === 'static' || !columnType) {
    switch (column.dataType) {
      case 'text': {
        const icon = getIconForTextColumn(column);
        const title = column.dataSemanticType || 'Text';
        return { icon, title };
      }
      case 'number':
        return { icon: <Hash size={16} />, title: 'Number' };
      case 'boolean':
        return { icon: <CheckCircle size={16} />, title: 'Boolean' };
      case 'date':
        return { icon: <Calendar size={16} />, title: 'Date' };
      case 'json':
        return { icon: <Braces size={16} />, title: 'JSON' };
      case 'email':
        return { icon: <AtSign size={16} />, title: 'Email' };
      case 'url':
        return { icon: <Link2 size={16} />, title: 'URL' };
      default:
        return { icon: <HelpCircle size={16} />, title: 'Other' };
    }
  }

  return { icon: <HelpCircle size={16} />, title: 'Other' };
};

