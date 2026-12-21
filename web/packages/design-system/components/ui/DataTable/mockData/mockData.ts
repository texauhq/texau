import type { CompanyData } from '../types';

export const mockData: CompanyData[] = [
    {
        id: '1',
        domain: 'disney.com',
        company: {
            name: 'Disney',
            logo: 'https://images.unsplash.com/photo-1611095564099-a8b39afe4f55?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Yuki Tanaka',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Marketing'
        },
        jobOpenings: {
            count: 48,
            trend: 'up'
        },
        website: 'https://www.disney.com',
        industry: 'Entertainment',
        size: '10,000+',
        location: 'Burbank, CA',
        status: 'active'
    },
    {
        id: '2',
        domain: 'aws.amazon.com',
        company: {
            name: 'AWS',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Alessandro Rossi',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'Principal Engineer'
        },
        jobOpenings: {
            count: 32,
            trend: 'up'
        },
        website: 'https://aws.amazon.com',
        industry: 'Cloud Computing',
        size: '10,000+',
        location: 'Seattle, WA',
        status: 'active'
    },
    {
        id: '3',
        domain: 'microsoft.com',
        company: {
            name: 'Microsoft',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Freya Andersen',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'Product Manager'
        },
        jobOpenings: {
            count: 16,
            trend: 'stable'
        },
        website: 'https://www.microsoft.com',
        industry: 'Technology',
        size: '10,000+',
        location: 'Redmond, WA',
        status: 'active'
    },
    {
        id: '4',
        domain: 'walmart.com',
        company: {
            name: 'Walmart',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: false
        },
        contact: {
            name: 'Raj Patel',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'VP of Technology'
        },
        jobOpenings: {
            count: 88,
            trend: 'up'
        },
        website: 'https://www.walmart.com',
        industry: 'Retail',
        size: '10,000+',
        location: 'Bentonville, AR',
        status: 'pending'
    },
    {
        id: '5',
        domain: 'spotify.com',
        company: {
            name: 'Spotify',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Elena Kozlov',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Senior Designer'
        },
        jobOpenings: {
            count: 101,
            trend: 'up'
        },
        website: 'https://www.spotify.com',
        industry: 'Music Streaming',
        size: '1,000-5,000',
        location: 'Stockholm, Sweden',
        status: 'active'
    },
    {
        id: '6',
        domain: 'google.com',
        company: {
            name: 'Google',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Miguel Silva',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Staff Engineer'
        },
        jobOpenings: {
            count: 62,
            trend: 'stable'
        },
        website: 'https://www.google.com',
        industry: 'Technology',
        size: '10,000+',
        location: 'Mountain View, CA',
        status: 'active'
    },
    {
        id: '7',
        domain: 'zapier.com',
        company: {
            name: 'Zapier',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Matt Garcia',
            avatar: 'https://images.unsplash.com/photo-1519345182560-3f2917c472ef?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Growth'
        },
        jobOpenings: {
            count: 42,
            trend: 'up'
        },
        website: 'https://zapier.com',
        industry: 'Automation',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '8',
        domain: 'netflix.com',
        company: {
            name: 'Netflix',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Sarah Johnson',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Content Director'
        },
        jobOpenings: {
            count: 73,
            trend: 'up'
        },
        website: 'https://www.netflix.com',
        industry: 'Streaming',
        size: '10,000+',
        location: 'Los Gatos, CA',
        status: 'active'
    },
    {
        id: '9',
        domain: 'airbnb.com',
        company: {
            name: 'Airbnb',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'David Chen',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'VP of Engineering'
        },
        jobOpenings: {
            count: 29,
            trend: 'stable'
        },
        website: 'https://www.airbnb.com',
        industry: 'Travel',
        size: '5,000-10,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '10',
        domain: 'uber.com',
        company: {
            name: 'Uber',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Maria Rodriguez',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Operations'
        },
        jobOpenings: {
            count: 156,
            trend: 'up'
        },
        website: 'https://www.uber.com',
        industry: 'Transportation',
        size: '10,000+',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '11',
        domain: 'slack.com',
        company: {
            name: 'Slack',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'James Wilson',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Product Lead'
        },
        jobOpenings: {
            count: 34,
            trend: 'stable'
        },
        website: 'https://slack.com',
        industry: 'Communication',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '12',
        domain: 'shopify.com',
        company: {
            name: 'Shopify',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Lisa Park',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Sales'
        },
        jobOpenings: {
            count: 89,
            trend: 'up'
        },
        website: 'https://www.shopify.com',
        industry: 'E-commerce',
        size: '5,000-10,000',
        location: 'Ottawa, Canada',
        status: 'active'
    },
    {
        id: '13',
        domain: 'stripe.com',
        company: {
            name: 'Stripe',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Alex Thompson',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Engineering Manager'
        },
        jobOpenings: {
            count: 67,
            trend: 'up'
        },
        website: 'https://stripe.com',
        industry: 'Fintech',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '14',
        domain: 'figma.com',
        company: {
            name: 'Figma',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Emma Davis',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Design Director'
        },
        jobOpenings: {
            count: 45,
            trend: 'up'
        },
        website: 'https://www.figma.com',
        industry: 'Design Tools',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '15',
        domain: 'notion.so',
        company: {
            name: 'Notion',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Ryan Kim',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'Product Manager'
        },
        jobOpenings: {
            count: 23,
            trend: 'stable'
        },
        website: 'https://www.notion.so',
        industry: 'Productivity',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '16',
        domain: 'zoom.us',
        company: {
            name: 'Zoom',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Jennifer Lee',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'VP of Marketing'
        },
        jobOpenings: {
            count: 112,
            trend: 'up'
        },
        website: 'https://zoom.us',
        industry: 'Video Conferencing',
        size: '5,000-10,000',
        location: 'San Jose, CA',
        status: 'active'
    },
    {
        id: '17',
        domain: 'dropbox.com',
        company: {
            name: 'Dropbox',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Michael Brown',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Engineering'
        },
        jobOpenings: {
            count: 78,
            trend: 'stable'
        },
        website: 'https://www.dropbox.com',
        industry: 'Cloud Storage',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '18',
        domain: 'github.com',
        company: {
            name: 'GitHub',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Sofia Martinez',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Developer Relations'
        },
        jobOpenings: {
            count: 56,
            trend: 'up'
        },
        website: 'https://github.com',
        industry: 'Developer Tools',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '19',
        domain: 'twilio.com',
        company: {
            name: 'Twilio',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Daniel Zhang',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Solutions Architect'
        },
        jobOpenings: {
            count: 41,
            trend: 'up'
        },
        website: 'https://www.twilio.com',
        industry: 'Communication API',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '20',
        domain: 'mailchimp.com',
        company: {
            name: 'Mailchimp',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Rachel Green',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Marketing Director'
        },
        jobOpenings: {
            count: 33,
            trend: 'stable'
        },
        website: 'https://mailchimp.com',
        industry: 'Email Marketing',
        size: '1,000-5,000',
        location: 'Atlanta, GA',
        status: 'active'
    },
    {
        id: '21',
        domain: 'canva.com',
        company: {
            name: 'Canva',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Oliver Smith',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Design'
        },
        jobOpenings: {
            count: 67,
            trend: 'up'
        },
        website: 'https://www.canva.com',
        industry: 'Design Platform',
        size: '1,000-5,000',
        location: 'Sydney, Australia',
        status: 'active'
    },
    {
        id: '22',
        domain: 'asana.com',
        company: {
            name: 'Asana',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Nina Patel',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Product Manager'
        },
        jobOpenings: {
            count: 28,
            trend: 'stable'
        },
        website: 'https://asana.com',
        industry: 'Project Management',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '23',
        domain: 'trello.com',
        company: {
            name: 'Trello',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Carlos Mendez',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Engineering Lead'
        },
        jobOpenings: {
            count: 19,
            trend: 'down'
        },
        website: 'https://trello.com',
        industry: 'Project Management',
        size: '100-500',
        location: 'New York, NY',
        status: 'inactive'
    },
    {
        id: '24',
        domain: 'hubspot.com',
        company: {
            name: 'HubSpot',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Amanda Foster',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'VP of Sales'
        },
        jobOpenings: {
            count: 134,
            trend: 'up'
        },
        website: 'https://www.hubspot.com',
        industry: 'Marketing Automation',
        size: '5,000-10,000',
        location: 'Cambridge, MA',
        status: 'active'
    },
    {
        id: '25',
        domain: 'salesforce.com',
        company: {
            name: 'Salesforce',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Kevin Johnson',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'Enterprise Sales'
        },
        jobOpenings: {
            count: 298,
            trend: 'up'
        },
        website: 'https://www.salesforce.com',
        industry: 'CRM',
        size: '10,000+',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '26',
        domain: 'adobe.com',
        company: {
            name: 'Adobe',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Priya Sharma',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'Creative Director'
        },
        jobOpenings: {
            count: 187,
            trend: 'stable'
        },
        website: 'https://www.adobe.com',
        industry: 'Creative Software',
        size: '10,000+',
        location: 'San Jose, CA',
        status: 'active'
    },
    {
        id: '27',
        domain: 'atlassian.com',
        company: {
            name: 'Atlassian',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Tom Wilson',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Head of Product'
        },
        jobOpenings: {
            count: 89,
            trend: 'up'
        },
        website: 'https://www.atlassian.com',
        industry: 'Developer Tools',
        size: '5,000-10,000',
        location: 'Sydney, Australia',
        status: 'active'
    },
    {
        id: '28',
        domain: 'okta.com',
        company: {
            name: 'Okta',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Lisa Chen',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Security Architect'
        },
        jobOpenings: {
            count: 76,
            trend: 'up'
        },
        website: 'https://www.okta.com',
        industry: 'Identity Management',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '29',
        domain: 'datadoghq.com',
        company: {
            name: 'Datadog',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Marcus Rodriguez',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'DevOps Engineer'
        },
        jobOpenings: {
            count: 52,
            trend: 'up'
        },
        website: 'https://www.datadoghq.com',
        industry: 'Monitoring',
        size: '1,000-5,000',
        location: 'New York, NY',
        status: 'active'
    },
    {
        id: '30',
        domain: 'mongodb.com',
        company: {
            name: 'MongoDB',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Sarah Kim',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Database Engineer'
        },
        jobOpenings: {
            count: 43,
            trend: 'stable'
        },
        website: 'https://www.mongodb.com',
        industry: 'Database',
        size: '1,000-5,000',
        location: 'New York, NY',
        status: 'active'
    },
    {
        id: '31',
        domain: 'elastic.co',
        company: {
            name: 'Elastic',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'David Park',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Search Engineer'
        },
        jobOpenings: {
            count: 38,
            trend: 'up'
        },
        website: 'https://www.elastic.co',
        industry: 'Search & Analytics',
        size: '1,000-5,000',
        location: 'Mountain View, CA',
        status: 'active'
    },
    {
        id: '32',
        domain: 'confluent.io',
        company: {
            name: 'Confluent',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Anna Lee',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Data Engineer'
        },
        jobOpenings: {
            count: 25,
            trend: 'stable'
        },
        website: 'https://www.confluent.io',
        industry: 'Data Streaming',
        size: '500-1,000',
        location: 'Mountain View, CA',
        status: 'active'
    },
    {
        id: '33',
        domain: 'snowflake.com',
        company: {
            name: 'Snowflake',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Robert Chen',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Data Architect'
        },
        jobOpenings: {
            count: 91,
            trend: 'up'
        },
        website: 'https://www.snowflake.com',
        industry: 'Data Warehouse',
        size: '1,000-5,000',
        location: 'San Mateo, CA',
        status: 'active'
    },
    {
        id: '34',
        domain: 'palantir.com',
        company: {
            name: 'Palantir',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Jennifer Wu',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Data Scientist'
        },
        jobOpenings: {
            count: 67,
            trend: 'up'
        },
        website: 'https://www.palantir.com',
        industry: 'Data Analytics',
        size: '1,000-5,000',
        location: 'Denver, CO',
        status: 'active'
    },
    {
        id: '35',
        domain: 'databricks.com',
        company: {
            name: 'Databricks',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Michael Torres',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'ML Engineer'
        },
        jobOpenings: {
            count: 84,
            trend: 'up'
        },
        website: 'https://www.databricks.com',
        industry: 'Data & AI',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '36',
        domain: 'hashi.com',
        company: {
            name: 'HashiCorp',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Elena Rodriguez',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'Infrastructure Engineer'
        },
        jobOpenings: {
            count: 46,
            trend: 'stable'
        },
        website: 'https://www.hashicorp.com',
        industry: 'Infrastructure',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '37',
        domain: 'cloudflare.com',
        company: {
            name: 'Cloudflare',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'James Liu',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Network Engineer'
        },
        jobOpenings: {
            count: 72,
            trend: 'up'
        },
        website: 'https://www.cloudflare.com',
        industry: 'CDN & Security',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '38',
        domain: 'fastly.com',
        company: {
            name: 'Fastly',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Sophie Anderson',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Performance Engineer'
        },
        jobOpenings: {
            count: 31,
            trend: 'stable'
        },
        website: 'https://www.fastly.com',
        industry: 'Edge Computing',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '39',
        domain: 'vercel.com',
        company: {
            name: 'Vercel',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Alex Kim',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Frontend Engineer'
        },
        jobOpenings: {
            count: 19,
            trend: 'up'
        },
        website: 'https://vercel.com',
        industry: 'Web Development',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '40',
        domain: 'netlify.com',
        company: {
            name: 'Netlify',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Maria Santos',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'DevOps Engineer'
        },
        jobOpenings: {
            count: 22,
            trend: 'stable'
        },
        website: 'https://www.netlify.com',
        industry: 'Web Development',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '41',
        domain: 'circleci.com',
        company: {
            name: 'CircleCI',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Daniel Park',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'Platform Engineer'
        },
        jobOpenings: {
            count: 35,
            trend: 'up'
        },
        website: 'https://circleci.com',
        industry: 'CI/CD',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '42',
        domain: 'gitlab.com',
        company: {
            name: 'GitLab',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Lisa Wang',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'DevOps Manager'
        },
        jobOpenings: {
            count: 58,
            trend: 'up'
        },
        website: 'https://gitlab.com',
        industry: 'DevOps Platform',
        size: '1,000-5,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '43',
        domain: 'docker.com',
        company: {
            name: 'Docker',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Ryan Murphy',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Container Engineer'
        },
        jobOpenings: {
            count: 41,
            trend: 'stable'
        },
        website: 'https://www.docker.com',
        industry: 'Containerization',
        size: '500-1,000',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '44',
        domain: 'kubernetes.io',
        company: {
            name: 'Kubernetes',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Amanda Johnson',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Platform Architect'
        },
        jobOpenings: {
            count: 27,
            trend: 'up'
        },
        website: 'https://kubernetes.io',
        industry: 'Container Orchestration',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '45',
        domain: 'terraform.io',
        company: {
            name: 'Terraform',
            logo: 'https://images.unsplash.com/photo-1633419461186-7d40a38105ec?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Chris Davis',
            avatar: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?w=32&h=32&fit=crop&crop=face',
            title: 'Infrastructure Engineer'
        },
        jobOpenings: {
            count: 33,
            trend: 'stable'
        },
        website: 'https://www.terraform.io',
        industry: 'Infrastructure as Code',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '46',
        domain: 'ansible.com',
        company: {
            name: 'Ansible',
            logo: 'https://images.unsplash.com/photo-1556742049-0cfed4f6a45d?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Jessica Brown',
            avatar: 'https://images.unsplash.com/photo-1494790108755-2616b1e13a75?w=32&h=32&fit=crop&crop=face',
            title: 'Automation Engineer'
        },
        jobOpenings: {
            count: 29,
            trend: 'stable'
        },
        website: 'https://www.ansible.com',
        industry: 'Configuration Management',
        size: '100-500',
        location: 'Raleigh, NC',
        status: 'active'
    },
    {
        id: '47',
        domain: 'puppet.com',
        company: {
            name: 'Puppet',
            logo: 'https://images.unsplash.com/photo-1611339555312-e607c8352fd7?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Mark Wilson',
            avatar: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=32&h=32&fit=crop&crop=face',
            title: 'DevOps Engineer'
        },
        jobOpenings: {
            count: 18,
            trend: 'down'
        },
        website: 'https://puppet.com',
        industry: 'Configuration Management',
        size: '100-500',
        location: 'Portland, OR',
        status: 'pending'
    },
    {
        id: '48',
        domain: 'chef.io',
        company: {
            name: 'Chef',
            logo: 'https://images.unsplash.com/photo-1573804633927-bfcbcd909acd?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Sarah Taylor',
            avatar: 'https://images.unsplash.com/photo-1438761681033-6461ffad8d80?w=32&h=32&fit=crop&crop=face',
            title: 'Infrastructure Manager'
        },
        jobOpenings: {
            count: 15,
            trend: 'down'
        },
        website: 'https://www.chef.io',
        industry: 'Configuration Management',
        size: '100-500',
        location: 'Seattle, WA',
        status: 'inactive'
    },
    {
        id: '49',
        domain: 'jenkins.io',
        company: {
            name: 'Jenkins',
            logo: 'https://images.unsplash.com/photo-1611224923853-80b023f02d71?w=32&h=32&fit=crop&crop=face',
            verified: true
        },
        contact: {
            name: 'Tom Anderson',
            avatar: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?w=32&h=32&fit=crop&crop=face',
            title: 'Build Engineer'
        },
        jobOpenings: {
            count: 24,
            trend: 'stable'
        },
        website: 'https://www.jenkins.io',
        industry: 'CI/CD',
        size: '100-500',
        location: 'San Francisco, CA',
        status: 'active'
    },
    {
        id: '50',
        domain: 'travis-ci.com',
        company: {
            name: 'Travis CI',
            logo: 'https://images.unsplash.com/photo-1523474253046-8cd2748b5fd2?w=32&h=32&fit=crop&crop=face',
            verified: false
        },
        contact: {
            name: 'Rachel Green',
            avatar: 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?w=32&h=32&fit=crop&crop=face',
            title: 'Platform Engineer'
        },
        jobOpenings: {
            count: 12,
            trend: 'down'
        },
        website: 'https://travis-ci.com',
        industry: 'CI/CD',
        size: '100-500',
        location: 'Berlin, Germany',
        status: 'inactive'
    }
];
