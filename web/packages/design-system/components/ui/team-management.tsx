import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Switch } from '@repo/design-system/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '@repo/design-system/components/ui/dialog';
import { Alert, AlertDescription } from '@repo/design-system/components/ui/alert';
import { Avatar, AvatarFallback, AvatarImage } from '@repo/design-system/components/ui/avatar';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Users,
    UserPlus,
    Shield,
    CreditCard,
    Settings,
    Mail,
    Crown,
    Eye,
    Edit,
    Trash2,
    MoreHorizontal,
    Calendar,
    DollarSign,
    TrendingUp,
    Download,
    AlertTriangle,
    CheckCircle,
    Clock,
    Copy,
    Send,
    UserCheck,
    UserX,
    BarChart3,
    FileText,
    Link
} from 'lucide-react';

interface TeamMember {
    id: string;
    name: string;
    email: string;
    role: 'admin' | 'member' | 'viewer';
    status: 'active' | 'pending' | 'suspended';
    lastActive: string;
    creditsUsed: number;
    joinDate: string;
    avatar?: string;
}

interface BillingInfo {
    plan: 'starter' | 'professional' | 'enterprise';
    status: 'active' | 'trial' | 'overdue' | 'canceled';
    billingCycle: 'monthly' | 'annual';
    nextBilling: string;
    amount: number;
    creditsIncluded: number;
    creditsUsed: number;
    overage: number;
}

interface Invoice {
    id: string;
    date: string;
    amount: number;
    status: 'paid' | 'pending' | 'overdue';
    items: Array<{
        description: string;
        quantity: number;
        rate: number;
        amount: number;
    }>;
}

export function TeamManagement() {
    const [inviteEmail, setInviteEmail] = useState('');
    const [inviteRole, setInviteRole] = useState('member');
    const [isInviting, setIsInviting] = useState(false);

    const [teamMembers] = useState<TeamMember[]>([
        {
            id: '1',
            name: 'Sarah Chen',
            email: 'sarah@company.com',
            role: 'admin',
            status: 'active',
            lastActive: '2 hours ago',
            creditsUsed: 1245,
            joinDate: '2024-01-15',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face'
        },
        {
            id: '2',
            name: 'Marcus Rodriguez',
            email: 'marcus@company.com',
            role: 'member',
            status: 'active',
            lastActive: '1 day ago',
            creditsUsed: 892,
            joinDate: '2024-01-20'
        },
        {
            id: '3',
            name: 'Emily Watson',
            email: 'emily@company.com',
            role: 'member',
            status: 'active',
            lastActive: '3 hours ago',
            creditsUsed: 567,
            joinDate: '2024-02-01'
        },
        {
            id: '4',
            name: 'Alex Johnson',
            email: 'alex@company.com',
            role: 'viewer',
            status: 'pending',
            lastActive: 'Never',
            creditsUsed: 0,
            joinDate: '2024-02-10'
        }
    ]);

    const [billingInfo] = useState<BillingInfo>({
        plan: 'professional',
        status: 'active',
        billingCycle: 'monthly',
        nextBilling: '2024-03-15',
        amount: 99,
        creditsIncluded: 10000,
        creditsUsed: 6789,
        overage: 0
    });

    const [invoices] = useState<Invoice[]>([
        {
            id: 'INV-2024-002',
            date: '2024-02-15',
            amount: 99.00,
            status: 'paid',
            items: [
                { description: 'Professional Plan', quantity: 1, rate: 99.00, amount: 99.00 }
            ]
        },
        {
            id: 'INV-2024-001',
            date: '2024-01-15',
            amount: 89.00,
            status: 'paid',
            items: [
                { description: 'Professional Plan', quantity: 1, rate: 89.00, amount: 89.00 }
            ]
        }
    ]);

    const sendInvite = async () => {
        if (!inviteEmail) return;

        setIsInviting(true);
        // Simulate API call
        setTimeout(() => {
            setIsInviting(false);
            setInviteEmail('');
            // Show success message
        }, 2000);
    };

    const getRoleIcon = (role: string) => {
        switch (role) {
            case 'admin':
                return <Crown className="w-4 h-4 text-warning" />;
            case 'member':
                return <Users className="w-4 h-4 text-primary" />;
            case 'viewer':
                return <Eye className="w-4 h-4 text-muted-foreground" />;
            default:
                return <Users className="w-4 h-4" />;
        }
    };

    const getStatusBadge = (status: string) => {
        switch (status) {
            case 'active':
                return <Badge className="bg-success/15 text-success">Active</Badge>;
            case 'pending':
                return <Badge className="bg-warning/15 text-warning">Pending</Badge>;
            case 'suspended':
                return <Badge className="bg-destructive/15 text-destructive">Suspended</Badge>;
            default:
                return <Badge variant="secondary">{status}</Badge>;
        }
    };

    const getPlanBadge = (plan: string) => {
        switch (plan) {
            case 'starter':
                return <Badge variant="outline">Starter</Badge>;
            case 'professional':
                return <Badge className="bg-primary text-primary-foreground">Professional</Badge>;
            case 'enterprise':
                return <Badge className="bg-primary text-primary-foreground">Enterprise</Badge>;
            default:
                return <Badge variant="secondary">{plan}</Badge>;
        }
    };

    const creditsUsagePercentage = (billingInfo.creditsUsed / billingInfo.creditsIncluded) * 100;

    return (
        <div className="space-y-6">
            {/* Header */}
            <div className="flex items-center justify-between">
                <div>
                    <h3 className="text-lg font-semibold">Team Management</h3>
                    <p className="text-sm text-muted-foreground">
                        Manage team members, roles, and billing for your workspace
                    </p>
                </div>
                <Dialog>
                    <DialogTrigger asChild>
                        <Button className="gap-2">
                            <UserPlus className="w-4 h-4" />
                            Invite Member
                        </Button>
                    </DialogTrigger>
                    <DialogContent>
                        <DialogHeader>
                            <DialogTitle>Invite Team Member</DialogTitle>
                            <DialogDescription>
                                Send an invitation to join your TexAu workspace
                            </DialogDescription>
                        </DialogHeader>
                        <div className="space-y-4">
                            <div>
                                <Label>Email Address</Label>
                                <Input
                                    type="email"
                                    placeholder="colleague@company.com"
                                    value={inviteEmail}
                                    onChange={(e) => setInviteEmail(e.target.value)}
                                />
                            </div>
                            <div>
                                <Label>Role</Label>
                                <Select value={inviteRole} onValueChange={setInviteRole}>
                                    <SelectTrigger>
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="admin">Admin - Full access</SelectItem>
                                        <SelectItem value="member">Member - Can create and run workflows</SelectItem>
                                        <SelectItem value="viewer">Viewer - Read-only access</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div className="flex justify-end gap-2">
                                <Button variant="outline">Cancel</Button>
                                <Button onClick={sendInvite} disabled={isInviting} className="gap-2">
                                    <Send className="w-4 h-4" />
                                    {isInviting ? 'Sending...' : 'Send Invite'}
                                </Button>
                            </div>
                        </div>
                    </DialogContent>
                </Dialog>
            </div>

            {/* Overview Cards */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Users className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Team Size</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{teamMembers.length}</p>
                        <p className="text-xs text-muted-foreground">
                            {teamMembers.filter(m => m.status === 'active').length} active
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <CreditCard className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Current Plan</span>
                        </div>
                        <div className="flex items-center gap-2 mt-1">
                            <p className="text-2xl font-bold capitalize">{billingInfo.plan}</p>
                            {getPlanBadge(billingInfo.plan)}
                        </div>
                        <p className="text-xs text-muted-foreground">
                            ${billingInfo.amount}/{billingInfo.billingCycle}
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <BarChart3 className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Credits Used</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">
                            {billingInfo.creditsUsed.toLocaleString()}
                        </p>
                        <p className="text-xs text-muted-foreground">
                            of {billingInfo.creditsIncluded.toLocaleString()} included
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Calendar className="w-4 h-4 text-teal-500" />
                            <span className="text-sm font-medium">Next Billing</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">
                            {new Date(billingInfo.nextBilling).getDate()}
                        </p>
                        <p className="text-xs text-muted-foreground">
                            {new Date(billingInfo.nextBilling).toLocaleDateString('en-US', {
                                month: 'short',
                                year: 'numeric'
                            })}
                        </p>
                    </CardContent>
                </Card>
            </div>

            {/* Usage Alert */}
            {creditsUsagePercentage > 80 && (
                <Alert>
                    <AlertTriangle className="h-4 w-4" />
                    <AlertDescription>
                        You've used {creditsUsagePercentage.toFixed(0)}% of your monthly credits.
                        Consider upgrading your plan or managing usage to avoid overages.
                    </AlertDescription>
                </Alert>
            )}

            <Tabs defaultValue="members" className="space-y-6">
                <TabsList className="grid w-full grid-cols-4">
                    <TabsTrigger value="members">Team Members</TabsTrigger>
                    <TabsTrigger value="billing">Billing & Plans</TabsTrigger>
                    <TabsTrigger value="usage">Usage Analytics</TabsTrigger>
                    <TabsTrigger value="settings">Settings</TabsTrigger>
                </TabsList>

                <TabsContent value="members" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <Users className="w-5 h-5" />
                                    Team Members
                                </div>
                                <CopyButton text="// Team member management\n// Invite, manage roles, track usage" />
                            </CardTitle>
                            <CardDescription>
                                Manage team member access, roles, and permissions
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {teamMembers.map((member) => (
                                    <div key={member.id} className="flex items-center justify-between p-4 border rounded-lg">
                                        <div className="flex items-center gap-3">
                                            <Avatar>
                                                <AvatarImage src={member.avatar} />
                                                <AvatarFallback>
                                                    {member.name.split(' ').map(n => n[0]).join('')}
                                                </AvatarFallback>
                                            </Avatar>
                                            <div>
                                                <div className="flex items-center gap-2">
                                                    <h4 className="font-medium">{member.name}</h4>
                                                    {getRoleIcon(member.role)}
                                                    {getStatusBadge(member.status)}
                                                </div>
                                                <p className="text-sm text-muted-foreground">{member.email}</p>
                                                <div className="flex items-center gap-4 text-xs text-muted-foreground mt-1">
                                                    <span>Last active: {member.lastActive}</span>
                                                    <span>Credits used: {member.creditsUsed.toLocaleString()}</span>
                                                    <span>Joined: {new Date(member.joinDate).toLocaleDateString()}</span>
                                                </div>
                                            </div>
                                        </div>

                                        <div className="flex items-center gap-2">
                                            <Select defaultValue={member.role}>
                                                <SelectTrigger className="w-32">
                                                    <SelectValue />
                                                </SelectTrigger>
                                                <SelectContent>
                                                    <SelectItem value="admin">Admin</SelectItem>
                                                    <SelectItem value="member">Member</SelectItem>
                                                    <SelectItem value="viewer">Viewer</SelectItem>
                                                </SelectContent>
                                            </Select>

                                            <Button variant="outline" size="sm" className="gap-1">
                                                <Edit className="w-3 h-3" />
                                            </Button>

                                            {member.role !== 'admin' && (
                                                <Button variant="destructive-outline" size="sm" className="gap-1">
                                                    <Trash2 className="w-3 h-3" />
                                                </Button>
                                            )}
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="billing" className="space-y-6">
                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                        {/* Current Plan */}
                        <Card>
                            <CardHeader>
                                <CardTitle className="flex items-center gap-2">
                                    <CreditCard className="w-5 h-5" />
                                    Current Plan
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="space-y-4">
                                <div className="flex items-center justify-between">
                                    <span className="font-medium">Plan</span>
                                    <div className="flex items-center gap-2">
                                        <span className="capitalize">{billingInfo.plan}</span>
                                        {getPlanBadge(billingInfo.plan)}
                                    </div>
                                </div>

                                <div className="flex items-center justify-between">
                                    <span className="font-medium">Billing Cycle</span>
                                    <span className="capitalize">{billingInfo.billingCycle}</span>
                                </div>

                                <div className="flex items-center justify-between">
                                    <span className="font-medium">Amount</span>
                                    <span>${billingInfo.amount}/{billingInfo.billingCycle.slice(0, -2)}</span>
                                </div>

                                <div className="flex items-center justify-between">
                                    <span className="font-medium">Next Billing</span>
                                    <span>{new Date(billingInfo.nextBilling).toLocaleDateString()}</span>
                                </div>

                                <div className="pt-4 border-t space-y-2">
                                    <div className="flex items-center justify-between text-sm">
                                        <span>Credits Usage</span>
                                        <span>{billingInfo.creditsUsed.toLocaleString()} / {billingInfo.creditsIncluded.toLocaleString()}</span>
                                    </div>
                                    <div className="w-full bg-muted rounded-full h-2">
                                        <div
                                            className="bg-primary h-2 rounded-full transition-all"
                                            style={{ width: `${Math.min(creditsUsagePercentage, 100)}%` }}
                                        />
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        {creditsUsagePercentage.toFixed(1)}% of monthly allowance used
                                    </p>
                                </div>

                                <div className="flex gap-2 pt-4">
                                    <Button className="flex-1">Upgrade Plan</Button>
                                    <Button variant="outline" className="flex-1">Manage Billing</Button>
                                </div>
                            </CardContent>
                        </Card>

                        {/* Recent Invoices */}
                        <Card>
                            <CardHeader>
                                <CardTitle className="flex items-center justify-between">
                                    <div className="flex items-center gap-2">
                                        <FileText className="w-5 h-5" />
                                        Recent Invoices
                                    </div>
                                    <Button variant="outline" size="sm" className="gap-2">
                                        <Download className="w-4 h-4" />
                                        Download All
                                    </Button>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <div className="space-y-3">
                                    {invoices.map((invoice) => (
                                        <div key={invoice.id} className="flex items-center justify-between p-3 border rounded-lg">
                                            <div>
                                                <div className="flex items-center gap-2">
                                                    <span className="font-medium">{invoice.id}</span>
                                                    <Badge
                                                        className={
                                                            invoice.status === 'paid'
                                                                ? 'bg-success/15 text-success'
                                                                : invoice.status === 'pending'
                                                                    ? 'bg-warning/15 text-warning'
                                                                    : 'bg-destructive/15 text-destructive'
                                                        }
                                                    >
                                                        {invoice.status}
                                                    </Badge>
                                                </div>
                                                <p className="text-sm text-muted-foreground">
                                                    {new Date(invoice.date).toLocaleDateString()}
                                                </p>
                                            </div>
                                            <div className="text-right">
                                                <p className="font-medium">${invoice.amount.toFixed(2)}</p>
                                                <Button variant="ghost" size="sm" className="gap-1 h-6">
                                                    <Download className="w-3 h-3" />
                                                    PDF
                                                </Button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </TabsContent>

                <TabsContent value="usage" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <BarChart3 className="w-5 h-5" />
                                Team Usage Analytics
                            </CardTitle>
                            <CardDescription>
                                Monitor team activity and credit consumption across all members
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-6">
                                {/* Usage by Member */}
                                <div>
                                    <h4 className="font-medium mb-4">Credits Used by Team Member</h4>
                                    <div className="space-y-3">
                                        {teamMembers
                                            .filter(m => m.creditsUsed > 0)
                                            .sort((a, b) => b.creditsUsed - a.creditsUsed)
                                            .map((member) => {
                                                const percentage = (member.creditsUsed / billingInfo.creditsUsed) * 100;
                                                return (
                                                    <div key={member.id} className="flex items-center gap-3">
                                                        <Avatar className="w-8 h-8">
                                                            <AvatarImage src={member.avatar} />
                                                            <AvatarFallback className="text-xs">
                                                                {member.name.split(' ').map(n => n[0]).join('')}
                                                            </AvatarFallback>
                                                        </Avatar>
                                                        <div className="flex-1">
                                                            <div className="flex items-center justify-between mb-1">
                                                                <span className="text-sm font-medium">{member.name}</span>
                                                                <span className="text-sm">{member.creditsUsed.toLocaleString()} credits</span>
                                                            </div>
                                                            <div className="w-full bg-muted rounded-full h-2">
                                                                <div
                                                                    className="bg-primary h-2 rounded-full transition-all"
                                                                    style={{ width: `${percentage}%` }}
                                                                />
                                                            </div>
                                                            <p className="text-xs text-muted-foreground mt-1">
                                                                {percentage.toFixed(1)}% of team usage
                                                            </p>
                                                        </div>
                                                    </div>
                                                );
                                            })}
                                    </div>
                                </div>

                                {/* Activity Timeline */}
                                <div>
                                    <h4 className="font-medium mb-4">Recent Activity</h4>
                                    <div className="space-y-3">
                                        {[
                                            { user: 'Sarah Chen', action: 'Ran LinkedIn enrichment workflow', time: '2 hours ago', credits: 45 },
                                            { user: 'Marcus Rodriguez', action: 'Used AI personalization template', time: '4 hours ago', credits: 23 },
                                            { user: 'Emily Watson', action: 'Exported company research data', time: '1 day ago', credits: 12 },
                                            { user: 'Sarah Chen', action: 'Created new workflow template', time: '2 days ago', credits: 8 }
                                        ].map((activity, index) => (
                                            <div key={index} className="flex items-center justify-between p-3 bg-muted/30 rounded-lg">
                                                <div>
                                                    <p className="text-sm font-medium">{activity.user}</p>
                                                    <p className="text-xs text-muted-foreground">{activity.action}</p>
                                                </div>
                                                <div className="text-right">
                                                    <p className="text-sm">{activity.credits} credits</p>
                                                    <p className="text-xs text-muted-foreground">{activity.time}</p>
                                                </div>
                                            </div>
                                        ))}
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="settings" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Settings className="w-5 h-5" />
                                Workspace Settings
                            </CardTitle>
                            <CardDescription>
                                Configure workspace preferences and security settings
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-6">
                            <div className="space-y-4">
                                <div>
                                    <Label>Workspace Name</Label>
                                    <Input defaultValue="Acme Corp" />
                                </div>

                                <div>
                                    <Label>Workspace URL</Label>
                                    <div className="flex items-center gap-2">
                                        <Input defaultValue="acme-corp" />
                                        <span className="text-sm text-muted-foreground">.texau.com</span>
                                        <Button variant="outline" size="sm" className="gap-1">
                                            <Copy className="w-3 h-3" />
                                        </Button>
                                    </div>
                                </div>
                            </div>

                            <div className="space-y-4">
                                <h4 className="font-medium">Security & Permissions</h4>

                                <div className="flex items-center justify-between">
                                    <div>
                                        <Label>Require 2FA for all members</Label>
                                        <p className="text-xs text-muted-foreground">
                                            Enforce two-factor authentication for enhanced security
                                        </p>
                                    </div>
                                    <Switch />
                                </div>

                                <div className="flex items-center justify-between">
                                    <div>
                                        <Label>Allow guest access</Label>
                                        <p className="text-xs text-muted-foreground">
                                            Let non-members view shared workflows and results
                                        </p>
                                    </div>
                                    <Switch defaultChecked />
                                </div>

                                <div className="flex items-center justify-between">
                                    <div>
                                        <Label>Auto-expire invitations</Label>
                                        <p className="text-xs text-muted-foreground">
                                            Automatically expire team invitations after 7 days
                                        </p>
                                    </div>
                                    <Switch defaultChecked />
                                </div>
                            </div>

                            <div className="flex justify-end gap-2 pt-4 border-t">
                                <Button variant="outline">Cancel</Button>
                                <Button>Save Changes</Button>
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}