# EMMA ECS Deployment

Three CloudFormation stacks deployed in order:

## 1. Network (`network.yaml`)
VPC, public/private subnets, NAT gateway, security groups.

```bash
aws cloudformation deploy \
  --stack-name emma-network \
  --template-file infra/cfn/network.yaml \
  --parameter-overrides EnvironmentName=emma
```

## 2. Database (`database.yaml`)
RDS PostgreSQL 16 in private subnets, connection string stored in Secrets Manager.

```bash
aws cloudformation deploy \
  --stack-name emma-database \
  --template-file infra/cfn/database.yaml \
  --parameter-overrides \
    EnvironmentName=emma \
    DBMasterPassword=YourSecurePassword123
```

After deployment, run the migration:
```bash
DB_HOST=$(aws cloudformation describe-stacks --stack-name emma-database \
  --query "Stacks[0].Outputs[?OutputKey=='DBEndpoint'].OutputValue" --output text)
PGPASSWORD=YourSecurePassword123 psql -h $DB_HOST -U emma -d emma -f migrations/001_initial.sql
```

## 3. Service (`service.yaml`)
ECR, ECS Fargate cluster, ALB, task definition, auto-scaling.

```bash
# Build and push image
ECR_URI=$(aws cloudformation describe-stacks --stack-name emma-service \
  --query "Stacks[0].Outputs[?OutputKey=='ECRRepositoryURI'].OutputValue" --output text)

# First deploy (creates ECR repo - use a placeholder image or deploy twice)
aws cloudformation deploy \
  --stack-name emma-service \
  --template-file infra/cfn/service.yaml \
  --capabilities CAPABILITY_NAMED_IAM \
  --parameter-overrides \
    EnvironmentName=emma \
    ImageTag=latest

# Build and push
aws ecr get-login-password | docker login --username AWS --password-stdin $ECR_URI
docker build -t $ECR_URI:latest .
docker push $ECR_URI:latest

# Force new deployment
aws ecs update-service --cluster emma-cluster --service emma-service --force-new-deployment
```

## Teardown (reverse order)
```bash
aws cloudformation delete-stack --stack-name emma-service
aws cloudformation delete-stack --stack-name emma-database
aws cloudformation delete-stack --stack-name emma-network
```
