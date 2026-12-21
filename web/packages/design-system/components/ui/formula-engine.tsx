import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { Alert, AlertDescription } from '@repo/design-system/components/ui/alert';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Calculator,
    AlertTriangle,
    CheckCircle,
    Info,
    Zap,
    RefreshCw,
    Copy,
    Edit,
    Trash2,
    Plus,
    Code,
    Database,
    Type,
    Calendar,
    Hash
} from 'lucide-react';

interface FormulaCell {
    id: string;
    column: string;
    row: number;
    formula: string;
    result: any;
    status: 'success' | 'error' | 'pending';
    error?: string;
    dependencies: string[];
}

interface FormulaFunction {
    name: string;
    description: string;
    syntax: string;
    example: string;
    category: string;
}

const formulaFunctions: FormulaFunction[] = [
    {
        name: 'CONCAT',
        description: 'Concatenates multiple text values',
        syntax: 'CONCAT(text1, text2, ...)',
        example: 'CONCAT(A2, " ", B2)',
        category: 'text'
    },
    {
        name: 'IF',
        description: 'Returns one value if condition is true, another if false',
        syntax: 'IF(condition, value_if_true, value_if_false)',
        example: 'IF(C2="USA", "Domestic", "International")',
        category: 'logical'
    },
    {
        name: 'UPPER',
        description: 'Converts text to uppercase',
        syntax: 'UPPER(text)',
        example: 'UPPER(A2)',
        category: 'text'
    },
    {
        name: 'LOWER',
        description: 'Converts text to lowercase',
        syntax: 'LOWER(text)',
        example: 'LOWER(B2)',
        category: 'text'
    },
    {
        name: 'LEN',
        description: 'Returns the length of text',
        syntax: 'LEN(text)',
        example: 'LEN(A2)',
        category: 'text'
    },
    {
        name: 'TRIM',
        description: 'Removes extra spaces from text',
        syntax: 'TRIM(text)',
        example: 'TRIM(A2)',
        category: 'text'
    },
    {
        name: 'CONTAINS',
        description: 'Checks if text contains a substring',
        syntax: 'CONTAINS(text, search_text)',
        example: 'CONTAINS(A2, "@gmail.com")',
        category: 'text'
    },
    {
        name: 'REPLACE',
        description: 'Replaces text in a string',
        syntax: 'REPLACE(text, old_text, new_text)',
        example: 'REPLACE(A2, "Inc.", "Incorporated")',
        category: 'text'
    },
    {
        name: 'SPLIT',
        description: 'Splits text by a delimiter',
        syntax: 'SPLIT(text, delimiter, index)',
        example: 'SPLIT(A2, " ", 1)',
        category: 'text'
    },
    {
        name: 'AND',
        description: 'Returns true if all conditions are true',
        syntax: 'AND(condition1, condition2, ...)',
        example: 'AND(A2>0, B2<100)',
        category: 'logical'
    },
    {
        name: 'OR',
        description: 'Returns true if any condition is true',
        syntax: 'OR(condition1, condition2, ...)',
        example: 'OR(A2="USA", A2="Canada")',
        category: 'logical'
    },
    {
        name: 'NOT',
        description: 'Returns the opposite of a logical value',
        syntax: 'NOT(condition)',
        example: 'NOT(ISBLANK(A2))',
        category: 'logical'
    },
    {
        name: 'ISBLANK',
        description: 'Checks if a cell is empty',
        syntax: 'ISBLANK(cell)',
        example: 'ISBLANK(A2)',
        category: 'logical'
    },
    {
        name: 'COUNT',
        description: 'Counts non-empty cells in a range',
        syntax: 'COUNT(range)',
        example: 'COUNT(A2:A10)',
        category: 'math'
    },
    {
        name: 'SUM',
        description: 'Adds up numeric values',
        syntax: 'SUM(range)',
        example: 'SUM(A2:A10)',
        category: 'math'
    },
    {
        name: 'AVERAGE',
        description: 'Calculates the average of numeric values',
        syntax: 'AVERAGE(range)',
        example: 'AVERAGE(A2:A10)',
        category: 'math'
    },
    {
        name: 'MIN',
        description: 'Returns the minimum value',
        syntax: 'MIN(range)',
        example: 'MIN(A2:A10)',
        category: 'math'
    },
    {
        name: 'MAX',
        description: 'Returns the maximum value',
        syntax: 'MAX(range)',
        example: 'MAX(A2:A10)',
        category: 'math'
    },
    {
        name: 'NOW',
        description: 'Returns the current date and time',
        syntax: 'NOW()',
        example: 'NOW()',
        category: 'date'
    },
    {
        name: 'TODAY',
        description: 'Returns today\'s date',
        syntax: 'TODAY()',
        example: 'TODAY()',
        category: 'date'
    }
];

export function FormulaEngine() {
    const [selectedCell, setSelectedCell] = useState<string>('A1');
    const [currentFormula, setCurrentFormula] = useState<string>('');
    const [formulaCells] = useState<FormulaCell[]>([
        {
            id: '1',
            column: 'C',
            row: 2,
            formula: '=CONCAT(A2, " ", B2)',
            result: 'John Doe',
            status: 'success',
            dependencies: ['A2', 'B2']
        },
        {
            id: '2',
            column: 'D',
            row: 2,
            formula: '=IF(CONTAINS(B2, "@gmail.com"), "Personal", "Business")',
            result: 'Business',
            status: 'success',
            dependencies: ['B2']
        },
        {
            id: '3',
            column: 'E',
            row: 2,
            formula: '=UPPER(A2)',
            result: 'JOHN',
            status: 'success',
            dependencies: ['A2']
        },
        {
            id: '4',
            column: 'F',
            row: 2,
            formula: '=INVALID_FUNCTION(A2)',
            result: '#ERROR!',
            status: 'error',
            error: 'Unknown function: INVALID_FUNCTION',
            dependencies: ['A2']
        }
    ]);

    const sampleData = [
        { A: 'John', B: 'john@company.com', C: 'John Doe', D: 'Business', E: 'JOHN', F: '#ERROR!' },
        { A: 'Sarah', B: 'sarah@gmail.com', C: 'Sarah Chen', D: 'Personal', E: 'SARAH', F: '#ERROR!' },
        { A: 'Mike', B: 'mike@startup.io', C: 'Mike Wilson', D: 'Business', E: 'MIKE', F: '#ERROR!' }
    ];

    const getCategoryIcon = (category: string) => {
        switch (category) {
            case 'text':
                return <Type className="w-4 h-4 text-primary" />;
            case 'logical':
                return <Zap className="w-4 h-4 text-primary" />;
            case 'math':
                return <Calculator className="w-4 h-4 text-success" />;
            case 'date':
                return <Calendar className="w-4 h-4 text-primary" />;
            default:
                return <Code className="w-4 h-4 text-muted-foreground" />;
        }
    };

    const getStatusIcon = (status: string) => {
        switch (status) {
            case 'success':
                return <CheckCircle className="w-4 h-4 text-success" />;
            case 'error':
                return <AlertTriangle className="w-4 h-4 text-destructive" />;
            case 'pending':
                return <RefreshCw className="w-4 h-4 text-warning animate-spin" />;
            default:
                return <Info className="w-4 h-4 text-muted-foreground" />;
        }
    };

    return (
        <div className="space-y-6">
            {/* Header */}
            <div className="text-center space-y-2">
                <h3 className="text-lg font-semibold">Excel-Style Formula Engine</h3>
                <p className="text-sm text-muted-foreground">
                    Powerful spreadsheet-like formulas for data transformation and computation
                </p>
            </div>

            {/* Stats */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Code className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Functions</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{formulaFunctions.length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <CheckCircle className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Success Rate</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">
                            {Math.round((formulaCells.filter(c => c.status === 'success').length / formulaCells.length) * 100)}%
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Database className="w-4 h-4 text-teal-500" />
                            <span className="text-sm font-medium">Active Formulas</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{formulaCells.length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <AlertTriangle className="w-4 h-4 text-destructive" />
                            <span className="text-sm font-medium">Errors</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">
                            {formulaCells.filter(c => c.status === 'error').length}
                        </p>
                    </CardContent>
                </Card>
            </div>

            <Tabs defaultValue="editor" className="space-y-6">
                <TabsList className="grid w-full grid-cols-4">
                    <TabsTrigger value="editor">Formula Editor</TabsTrigger>
                    <TabsTrigger value="functions">Function Library</TabsTrigger>
                    <TabsTrigger value="examples">Live Examples</TabsTrigger>
                    <TabsTrigger value="errors">Error Handling</TabsTrigger>
                </TabsList>

                <TabsContent value="editor" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <Calculator className="w-5 h-5" />
                                    Formula Editor
                                </div>
                                <CopyButton text="// Excel-style formula engine with real-time evaluation" />
                            </CardTitle>
                            <CardDescription>
                                Create and edit formulas with instant preview and error detection
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                                <div>
                                    <Label>Selected Cell</Label>
                                    <Input value={selectedCell} onChange={(e) => setSelectedCell(e.target.value)} />
                                </div>
                                <div className="md:col-span-2">
                                    <Label>Formula</Label>
                                    <div className="flex gap-2">
                                        <Input
                                            value={currentFormula}
                                            onChange={(e) => setCurrentFormula(e.target.value)}
                                            placeholder='=CONCAT(A2, " ", B2)'
                                            className="font-mono"
                                        />
                                        <Button className="gap-2">
                                            <CheckCircle className="w-4 h-4" />
                                            Apply
                                        </Button>
                                    </div>
                                </div>
                            </div>

                            {/* Quick Formula Builder */}
                            <div className="bg-muted/30 rounded-lg p-4">
                                <h4 className="font-medium mb-3">Quick Functions</h4>
                                <div className="grid grid-cols-2 md:grid-cols-4 gap-2">
                                    {['CONCAT', 'IF', 'UPPER', 'CONTAINS', 'ISBLANK', 'NOW', 'SUM', 'AVERAGE'].map((func) => (
                                        <Button
                                            key={func}
                                            variant="outline"
                                            size="sm"
                                            onClick={() => setCurrentFormula(`=${func}()`)}
                                            className="text-xs"
                                        >
                                            {func}
                                        </Button>
                                    ))}
                                </div>
                            </div>

                            {/* Formula Preview */}
                            <div className="border rounded-lg p-4">
                                <h4 className="font-medium mb-2">Preview</h4>
                                {currentFormula ? (
                                    <div className="space-y-2">
                                        <div className="flex items-center gap-2">
                                            <span className="font-mono text-sm bg-muted px-2 py-1 rounded">
                                                {selectedCell}: {currentFormula}
                                            </span>
                                            <CheckCircle className="w-4 h-4 text-success" />
                                        </div>
                                        <p className="text-sm text-muted-foreground">
                                            Result: <span className="font-medium">Hello World</span>
                                        </p>
                                    </div>
                                ) : (
                                    <p className="text-sm text-muted-foreground">Enter a formula to see preview</p>
                                )}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="functions" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Code className="w-5 h-5" />
                                Function Library
                            </CardTitle>
                            <CardDescription>
                                Complete reference of available functions with syntax and examples
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {['text', 'logical', 'math', 'date'].map((category) => (
                                    <div key={category} className="space-y-3">
                                        <div className="flex items-center gap-2">
                                            {getCategoryIcon(category)}
                                            <h4 className="font-medium capitalize">{category} Functions</h4>
                                        </div>
                                        <div className="grid gap-3">
                                            {formulaFunctions
                                                .filter(func => func.category === category)
                                                .map((func) => (
                                                    <div key={func.name} className="border rounded-lg p-3">
                                                        <div className="flex items-center justify-between mb-2">
                                                            <h5 className="font-medium">{func.name}</h5>
                                                            <Button
                                                                variant="outline"
                                                                size="sm"
                                                                onClick={() => setCurrentFormula(`=${func.syntax}`)}
                                                                className="gap-1"
                                                            >
                                                                <Copy className="w-3 h-3" />
                                                                Use
                                                            </Button>
                                                        </div>
                                                        <p className="text-sm text-muted-foreground mb-2">{func.description}</p>
                                                        <div className="space-y-1">
                                                            <p className="text-xs">
                                                                <span className="font-medium">Syntax:</span>{' '}
                                                                <code className="bg-muted px-1 rounded">{func.syntax}</code>
                                                            </p>
                                                            <p className="text-xs">
                                                                <span className="font-medium">Example:</span>{' '}
                                                                <code className="bg-muted px-1 rounded">{func.example}</code>
                                                            </p>
                                                        </div>
                                                    </div>
                                                ))}
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="examples" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Database className="w-5 h-5" />
                                Live Formula Examples
                            </CardTitle>
                            <CardDescription>
                                See formulas in action with real data transformations
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            {/* Sample Data Table */}
                            <div className="overflow-x-auto">
                                <table className="w-full border-collapse border border-border">
                                    <thead>
                                        <tr className="bg-muted/20">
                                            <th className="border border-border p-2 text-left">#</th>
                                            <th className="border border-border p-2 text-left">A (First Name)</th>
                                            <th className="border border-border p-2 text-left">B (Email)</th>
                                            <th className="border border-border p-2 text-left">C (Full Name)</th>
                                            <th className="border border-border p-2 text-left">D (Email Type)</th>
                                            <th className="border border-border p-2 text-left">E (Upper Name)</th>
                                            <th className="border border-border p-2 text-left">F (Error)</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {sampleData.map((row, index) => (
                                            <tr key={index} className="hover:bg-muted/10">
                                                <td className="border border-border p-2">{index + 1}</td>
                                                <td className="border border-border p-2">{row.A}</td>
                                                <td className="border border-border p-2">{row.B}</td>
                                                <td className="border border-border p-2 bg-primary/5">{row.C}</td>
                                                <td className="border border-border p-2 bg-primary/5">{row.D}</td>
                                                <td className="border border-border p-2 bg-primary/5">{row.E}</td>
                                                <td className="border border-border p-2 bg-destructive/5 text-destructive">{row.F}</td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>

                            {/* Formula Explanations */}
                            <div className="mt-4 space-y-3">
                                <h4 className="font-medium">Formula Explanations:</h4>
                                <div className="grid gap-3">
                                    <div className="flex items-center gap-3 p-3 bg-primary/5 rounded-lg">
                                        <Badge variant="outline">C2</Badge>
                                        <code className="text-sm">=CONCAT(A2, &quot; &quot;, B2)</code>
                                        <span className="text-sm text-muted-foreground">Combines first name with email</span>
                                    </div>
                                    <div className="flex items-center gap-3 p-3 bg-primary/5 rounded-lg">
                                        <Badge variant="outline">D2</Badge>
                                        <code className="text-sm">=IF(CONTAINS(B2, &quot;@gmail.com&quot;), &quot;Personal&quot;, &quot;Business&quot;)</code>
                                        <span className="text-sm text-muted-foreground">Categorizes email type</span>
                                    </div>
                                    <div className="flex items-center gap-3 p-3 bg-primary/5 rounded-lg">
                                        <Badge variant="outline">E2</Badge>
                                        <code className="text-sm">=UPPER(A2)</code>
                                        <span className="text-sm text-muted-foreground">Converts name to uppercase</span>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="errors" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <AlertTriangle className="w-5 h-5" />
                                Error Handling & Debugging
                            </CardTitle>
                            <CardDescription>
                                Detailed error messages and debugging tools for formula troubleshooting
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            {/* Error Examples */}
                            <div className="space-y-3">
                                {formulaCells.filter(cell => cell.status === 'error').map((cell) => (
                                    <Alert key={cell.id} className="border-destructive/25">
                                        <AlertTriangle className="h-4 w-4" />
                                        <AlertDescription>
                                            <div className="space-y-2">
                                                <div className="flex items-center gap-2">
                                                    <Badge variant="outline">{cell.column}{cell.row}</Badge>
                                                    <code className="text-sm bg-muted px-2 py-1 rounded">{cell.formula}</code>
                                                </div>
                                                <p className="text-sm">
                                                    <span className="font-medium text-destructive">Error:</span> {cell.error}
                                                </p>
                                                <div className="flex items-center gap-2">
                                                    <Button variant="outline" size="sm" className="gap-1">
                                                        <Edit className="w-3 h-3" />
                                                        Fix Formula
                                                    </Button>
                                                    <Button variant="outline" size="sm" className="gap-1">
                                                        <RefreshCw className="w-3 h-3" />
                                                        Retry
                                                    </Button>
                                                </div>
                                            </div>
                                        </AlertDescription>
                                    </Alert>
                                ))}
                            </div>

                            {/* Common Error Types */}
                            <div className="space-y-3">
                                <h4 className="font-medium">Common Error Types:</h4>
                                <div className="grid gap-3">
                                    <div className="border rounded-lg p-3">
                                        <h5 className="font-medium text-destructive">#NAME?</h5>
                                        <p className="text-sm text-muted-foreground">
                                            Unknown function name or invalid cell reference
                                        </p>
                                        <code className="text-xs bg-muted px-1 rounded">Example: =UNKNOWNFUNC(A1)</code>
                                    </div>
                                    <div className="border rounded-lg p-3">
                                        <h5 className="font-medium text-destructive">#VALUE!</h5>
                                        <p className="text-sm text-muted-foreground">
                                            Wrong type of argument or operand
                                        </p>
                                        <code className="text-xs bg-muted px-1 rounded">Example: =SUM(&quot;text&quot;)</code>
                                    </div>
                                    <div className="border rounded-lg p-3">
                                        <h5 className="font-medium text-destructive">#REF!</h5>
                                        <p className="text-sm text-muted-foreground">
                                            Invalid cell reference
                                        </p>
                                        <code className="text-xs bg-muted px-1 rounded">Example: =A1:Z999999</code>
                                    </div>
                                    <div className="border rounded-lg p-3">
                                        <h5 className="font-medium text-destructive">#CIRCULAR!</h5>
                                        <p className="text-sm text-muted-foreground">
                                            Circular reference detected
                                        </p>
                                        <code className="text-xs bg-muted px-1 rounded">Example: A1 = A1 + 1</code>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}